package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// mediaSource is one song's audio bytes, shared by everyone who reads them:
// the player, the waveform and a background download. YouTube audio URLs
// only serve byte ranges, so the bytes come one chunk at a time with HTTP
// Range requests; each chunk is fetched once and kept for the whole song,
// one request at a time, as googlevideo refuses parallel requests for the
// same stream. The background download fetches the whole song early, so a
// network hiccup or a URL that expires later in the song no longer stops
// playback, and a stream URL that is refused is renewed and the download
// goes on where it was, keeping the chunks it has.
type mediaSource struct {
	videoID  string
	itag     int
	client   *http.Client
	chunkLen int64
	ctx      context.Context
	cancel   context.CancelFunc
	sem      chan struct{} // one range request at a time
	wake     chan struct{} // the download goes on after a renewed URL

	// renew resolves a fresh stream URL when the current one is refused,
	// or is nil.
	renew func(context.Context) (StreamInfo, error)

	mu       sync.Mutex
	info     StreamInfo
	size     int64
	chunks   map[int64][]byte
	inflight map[int64]*chunkFetch
	want     int64 // the chunk a reader asked for last, downloaded first
	refs     int
	closed   bool
	loading  bool // the background download runs
	urlGen   int  // counts URL renewals
}

// chunkFetch is one chunk download in flight: whoever asks for the chunk
// while it runs waits for it instead of fetching the same range twice.
type chunkFetch struct {
	done chan struct{}
	b    []byte
	err  error
}

// streamStatusError is a refused range request: the URL no longer lets a
// fetch of these bytes through, so a fresh stream URL is needed rather than
// another try of this one.
type streamStatusError struct{ code int }

func (e *streamStatusError) Error() string { return fmt.Sprintf("stream range HTTP %d", e.code) }

func isRefusal(err error) bool {
	var se *streamStatusError
	return errors.As(err, &se) && (se.code == http.StatusForbidden || se.code == http.StatusNotFound ||
		se.code == http.StatusGone || se.code == http.StatusRequestedRangeNotSatisfiable)
}

// chunkLenFor is the largest range googlevideo serves the URL's client:
// 1 MiB for most, 512 KiB for the VR and TV clients.
func chunkLenFor(rawURL string) int64 {
	if tag := parseClientTag(rawURL); tag == "ANDROID_VR" || strings.HasPrefix(tag, "TVHTML5_SIMPLY") {
		return 512 << 10
	}
	return 1 << 20
}

// openMediaSource checks that the stream serves byte ranges, learns its
// size, and starts downloading it in the background. It has no readers yet:
// the source closes when the last reader or holder releases it.
func openMediaSource(ctx context.Context, videoID string, info StreamInfo) (*mediaSource, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	total, err := probeStreamSize(ctx, client, info)
	if err != nil {
		return nil, err
	}
	mctx, cancel := context.WithCancel(context.Background())
	m := &mediaSource{
		videoID:  videoID,
		itag:     info.Itag,
		client:   client,
		chunkLen: chunkLenFor(info.URL),
		ctx:      mctx,
		cancel:   cancel,
		sem:      make(chan struct{}, 1),
		wake:     make(chan struct{}, 1),
		info:     info,
		size:     total,
		chunks:   map[int64][]byte{},
		inflight: map[int64]*chunkFetch{},
	}
	return m, nil
}

// probeStreamSize asks for the first byte to learn the stream's length.
func probeStreamSize(ctx context.Context, client *http.Client, info StreamInfo) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return 0, err
	}
	setMediaHeaders(req, info)
	req.Header.Set("Range", "bytes=0-0")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		if resp.StatusCode == http.StatusOK {
			return 0, fmt.Errorf("stream tidak mendukung byte range")
		}
		return 0, &streamStatusError{code: resp.StatusCode}
	}
	// Content-Range: bytes 0-0/4261524
	cr := resp.Header.Get("Content-Range")
	slash := strings.LastIndex(cr, "/")
	if slash < 0 {
		return 0, fmt.Errorf("stream tanpa Content-Range")
	}
	total, err := strconv.ParseInt(cr[slash+1:], 10, 64)
	if err != nil || total <= 0 {
		if info.Size > 0 {
			return info.Size, nil
		}
		return 0, fmt.Errorf("ukuran stream tidak diketahui")
	}
	return total, nil
}

// hold adds a holder; each hold needs a release.
func (m *mediaSource) hold() {
	m.mu.Lock()
	m.refs++
	m.mu.Unlock()
}

// release drops a holder, and closes the source with the last one.
func (m *mediaSource) release() {
	m.mu.Lock()
	m.refs--
	last := m.refs <= 0 && !m.closed
	if last {
		m.closed = true
		m.chunks = map[int64][]byte{}
	}
	m.mu.Unlock()
	if last {
		m.cancel()
	}
}

// newReader returns a reader of its own over the source's bytes.
func (m *mediaSource) newReader() *rangeReader {
	m.hold()
	ctx, cancel := context.WithCancel(m.ctx)
	return &rangeReader{src: m, ctx: ctx, cancel: cancel}
}

// startDownload fetches every chunk in the background, the ones after
// what a reader asked for last first.
func (m *mediaSource) startDownload() {
	m.mu.Lock()
	if m.loading || m.closed {
		m.mu.Unlock()
		return
	}
	m.loading = true
	m.mu.Unlock()
	go func() {
		m.download()
		m.mu.Lock()
		m.loading = false
		m.mu.Unlock()
	}()
}

// usable reports whether info streams the same bytes as the source, so its
// URL can stand in for the source's.
func (m *mediaSource) usable(info StreamInfo) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.itag != 0 && info.Itag != 0 && info.Itag != m.itag {
		return false
	}
	return info.Size <= 0 || info.Size == m.size
}

// refresh swaps in a fresh URL for the same stream, keeping the chunks.
func (m *mediaSource) refresh(info StreamInfo) {
	m.mu.Lock()
	m.info = info
	m.urlGen++
	m.mu.Unlock()
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// complete reports whether every chunk is in.
func (m *mediaSource) complete() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.closed && int64(len(m.chunks)) >= m.chunkCountLocked()
}

func (m *mediaSource) chunkCountLocked() int64 {
	return (m.size + m.chunkLen - 1) / m.chunkLen
}

// nextMissing is the first chunk not in yet nor on its way, from the one a
// reader wants, then from the start; -1 when there is none.
func (m *mediaSource) nextMissing() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.chunkCountLocked()
	from := min(max(m.want, 0), n)
	for _, span := range [][2]int64{{from, n}, {0, from}} {
		for i := span[0]; i < span[1]; i++ {
			if _, ok := m.chunks[i]; ok {
				continue
			}
			if _, ok := m.inflight[i]; ok {
				continue
			}
			return i
		}
	}
	return -1
}

func (m *mediaSource) download() {
	renewals := 0
	for m.ctx.Err() == nil {
		idx := m.nextMissing()
		if idx < 0 {
			m.mu.Lock()
			done := int64(len(m.chunks)) >= m.chunkCountLocked()
			m.mu.Unlock()
			if done {
				return
			}
			// What is left is on its way for a reader: wait for it.
			select {
			case <-m.ctx.Done():
				return
			case <-time.After(300 * time.Millisecond):
			}
			continue
		}
		_, err := m.chunk(m.ctx, idx)
		if err == nil {
			continue
		}
		if m.ctx.Err() != nil {
			return
		}
		if !isRefusal(err) {
			// The network: try again a little later.
			select {
			case <-m.ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			continue
		}
		// The URL is spent: a fresh one for the same stream, and on.
		if m.renew == nil || renewals >= 4 {
			return
		}
		renewals++
		rctx, cancel := context.WithTimeout(m.ctx, 45*time.Second)
		info, rerr := m.renew(rctx)
		cancel()
		if rerr != nil || !m.usable(info) {
			select {
			case <-m.ctx.Done():
				return
			case <-m.wake: // the player renewed it meanwhile
			case <-time.After(5 * time.Second):
			}
			continue
		}
		m.refresh(info)
		select {
		case <-m.wake: // drop our own wake-up
		default:
		}
	}
}

// chunk returns chunk idx, fetching it if no one has yet; whoever asks
// while it is fetched waits for the same fetch.
func (m *mediaSource) chunk(ctx context.Context, idx int64) ([]byte, error) {
	for {
		m.mu.Lock()
		if m.closed {
			m.mu.Unlock()
			return nil, context.Canceled
		}
		if b, ok := m.chunks[idx]; ok {
			m.mu.Unlock()
			return b, nil
		}
		if call, ok := m.inflight[idx]; ok {
			m.mu.Unlock()
			select {
			case <-call.done:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if call.err != nil && errors.Is(call.err, context.Canceled) && ctx.Err() == nil && m.ctx.Err() == nil {
				continue // its asker went away; fetch it for us
			}
			return call.b, call.err
		}
		call := &chunkFetch{done: make(chan struct{})}
		m.inflight[idx] = call
		m.mu.Unlock()

		b, err := m.fetchChunk(ctx, idx)

		m.mu.Lock()
		call.b, call.err = b, err
		if err == nil && !m.closed {
			m.chunks[idx] = b
		}
		if m.inflight[idx] == call {
			delete(m.inflight, idx)
		}
		close(call.done)
		m.mu.Unlock()
		return b, err
	}
}

func (m *mediaSource) fetchChunk(ctx context.Context, idx int64) ([]byte, error) {
	select {
	case m.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-m.sem }()

	m.mu.Lock()
	size := m.size
	m.mu.Unlock()
	from := idx * m.chunkLen
	to := min(from+m.chunkLen-1, size-1)
	want := to - from + 1
	var lastErr error
	// A stream that answers a range with a short body or times out gets a
	// few retries; a refusal (403/410/416) means the URL itself is spent,
	// and a fresh one is needed.
	for attempt := 0; attempt < 6; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 400 * time.Millisecond):
			}
		}
		b, err := m.fetchChunkOnce(ctx, from, to)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// A single quick retry catches a transient refusal.
			if isRefusal(err) && attempt >= 1 {
				return nil, err
			}
			lastErr = err
			continue
		}
		if int64(len(b)) != want {
			lastErr = fmt.Errorf("stream chunk %d tidak lengkap: %d dari %d byte", idx, len(b), want)
			continue
		}
		return b, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("stream chunk %d gagal", idx)
	}
	return nil, lastErr
}

// fetchChunkOnce asks for bytes from-to of the stream once. It checks that
// the answer is the range it asked for: a mismatched or short body must
// never reach the decoder, which would take it as the end of the song.
func (m *mediaSource) fetchChunkOnce(ctx context.Context, from, to int64) ([]byte, error) {
	m.mu.Lock()
	info := m.info
	m.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return nil, err
	}
	setMediaHeaders(req, info)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, to))
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return nil, &streamStatusError{code: resp.StatusCode}
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusOK {
		// The server ignored Range and sent the file from its start.
		if int64(len(b)) <= to {
			return nil, fmt.Errorf("stream balas HTTP 200 dengan %d byte", len(b))
		}
		return b[from : to+1], nil
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		// bytes <from>-<to>/<total>
		var a, z, total int64
		if n, _ := fmt.Sscanf(cr, "bytes %d-%d/%d", &a, &z, &total); n == 3 {
			if a != from || z != a+int64(len(b))-1 || total < z+1 {
				return nil, fmt.Errorf("stream Content-Range tidak cocok: %s (minta %d-%d)", cr, from, to)
			}
		}
	}
	return b, nil
}

// rangeReader is an io.ReadSeeker over a mediaSource, with a position of
// its own. Closing it releases the source.
type rangeReader struct {
	src    *mediaSource
	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	pos    int64
	closed bool
}

// newRangeReader opens a source for info that only this reader holds, and
// downloads it in the background.
func newRangeReader(ctx context.Context, info StreamInfo) (*rangeReader, error) {
	m, err := openMediaSource(ctx, "", info)
	if err != nil {
		return nil, err
	}
	r := m.newReader()
	m.startDownload()
	return r, nil
}

func (r *rangeReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	closed, pos := r.closed, r.pos
	r.mu.Unlock()
	m := r.src
	m.mu.Lock()
	size, chunkLen := m.size, m.chunkLen
	idx := pos / chunkLen
	m.want = idx
	m.mu.Unlock()
	if closed || pos >= size {
		return 0, io.EOF
	}
	b, err := r.chunkRenewing(idx)
	if err != nil {
		return 0, err
	}
	off := pos % chunkLen
	if off >= int64(len(b)) {
		// Only the real end of the file is io.EOF; a short chunk must not
		// read as the song ending.
		return 0, fmt.Errorf("stream chunk %d berhenti di %d byte", idx, len(b))
	}
	n := copy(p, b[off:])
	r.mu.Lock()
	r.pos += int64(n)
	r.mu.Unlock()
	return n, nil
}

// chunkRenewing fetches chunk idx, and when the URL is refused waits for
// the source to renew it and tries again: the song holds for a moment
// instead of ending.
func (r *rangeReader) chunkRenewing(idx int64) ([]byte, error) {
	m := r.src
	for tries := 0; ; tries++ {
		m.mu.Lock()
		gen := m.urlGen
		m.mu.Unlock()
		b, err := m.chunk(r.ctx, idx)
		if err == nil || !isRefusal(err) || m.renew == nil || tries >= 3 {
			return b, err
		}
		if !m.waitRenewed(r.ctx, gen, 45*time.Second) {
			return nil, err
		}
	}
}

// waitRenewed waits until the URL is renewed past gen, having the
// background download renew it.
func (m *mediaSource) waitRenewed(ctx context.Context, gen int, timeout time.Duration) bool {
	m.startDownload()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		renewed := m.urlGen != gen
		m.mu.Unlock()
		if renewed {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(150 * time.Millisecond):
		}
	}
	return false
}

func (r *rangeReader) Seek(offset int64, whence int) (int64, error) {
	r.src.mu.Lock()
	size := r.src.size
	r.src.mu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	var abs int64
	switch whence {
	case io.SeekStart:
		abs = offset
	case io.SeekCurrent:
		abs = r.pos + offset
	case io.SeekEnd:
		abs = size + offset
	default:
		return 0, errors.New("rangeReader: invalid whence")
	}
	r.pos = min(max(abs, 0), size)
	return r.pos, nil
}

// Close stops this reader's waits and releases its hold on the source.
func (r *rangeReader) Close() error {
	r.mu.Lock()
	already := r.closed
	r.closed = true
	r.mu.Unlock()
	if already {
		return nil
	}
	r.cancel()
	r.src.release()
	return nil
}

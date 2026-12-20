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

// rangeReader is an io.ReadSeeker over a YouTube audio URL, which only
// serves byte ranges: it fetches one chunk at a time with HTTP Range
// requests, caches them, and prefetches the next chunk as it reads.
type rangeReader struct {
	url      string
	info     StreamInfo
	client   *http.Client
	size     int64
	pos      int64
	chunkLen int64
	ctx      context.Context
	cancel   context.CancelFunc

	mu       sync.Mutex
	chunks   map[int64][]byte
	inflight map[int64]*chunkFetch
	closed   bool
}

// chunkFetch is one chunk download in flight: whoever asks for the chunk
// while it runs waits for it instead of fetching the same range twice, as
// googlevideo refuses parallel requests for a range.
type chunkFetch struct {
	done chan struct{}
	b    []byte
	err  error
}

// streamStatusError is a refused range request: the URL no longer lets a
// fetch of these bytes through, so the app should resolve a fresh stream
// URL rather than retry this one.
type streamStatusError struct{ code int }

func (e *streamStatusError) Error() string { return fmt.Sprintf("stream range HTTP %d", e.code) }

func newRangeReader(ctx context.Context, info StreamInfo) (*rangeReader, error) {
	// googlevideo serves at most 1 MiB per range for most clients, and
	// 512 KiB for the VR and TV clients.
	chunk := int64(1 << 20)
	if tag := parseClientTag(info.URL); tag == "ANDROID_VR" || strings.HasPrefix(tag, "TVHTML5_SIMPLY") {
		chunk = 512 << 10
	}
	rctx, cancel := context.WithCancel(context.Background())
	r := &rangeReader{
		url:      info.URL,
		info:     info,
		client:   &http.Client{Timeout: 60 * time.Second},
		chunkLen: chunk,
		ctx:      rctx,
		cancel:   cancel,
		chunks:   map[int64][]byte{},
		inflight: map[int64]*chunkFetch{},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	setMediaHeaders(req, info)
	req.Header.Set("Range", "bytes=0-0")
	resp, err := r.client.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		cancel()
		if resp.StatusCode == http.StatusOK {
			return nil, fmt.Errorf("stream tidak mendukung byte range")
		}
		return nil, &streamStatusError{code: resp.StatusCode}
	}
	// Content-Range: bytes 0-0/4261524
	cr := resp.Header.Get("Content-Range")
	slash := strings.LastIndex(cr, "/")
	if slash < 0 {
		cancel()
		return nil, fmt.Errorf("stream tanpa Content-Range")
	}
	total, err := strconv.ParseInt(cr[slash+1:], 10, 64)
	if err != nil || total <= 0 {
		if info.Size > 0 {
			total = info.Size
		} else {
			cancel()
			return nil, fmt.Errorf("ukuran stream tidak diketahui")
		}
	}
	r.size = total
	return r, nil
}

func (r *rangeReader) chunkCount() int64 {
	return (r.size + r.chunkLen - 1) / r.chunkLen
}

func (r *rangeReader) fetchChunk(ctx context.Context, idx int64) ([]byte, error) {
	r.mu.Lock()
	size := r.size
	r.mu.Unlock()
	from := idx * r.chunkLen
	to := from + r.chunkLen - 1
	if to >= size {
		to = size - 1
	}
	want := to - from + 1
	var lastErr error
	// A stream that answers a range with a short body or times out gets a
	// few retries; a refusal (403/410/416) means the URL itself is spent,
	// and the player should resolve a fresh one at once.
	for attempt := 0; attempt < 6; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 400 * time.Millisecond):
			}
		}
		b, err := r.fetchChunkOnce(ctx, from, to)
		if err != nil {
			var se *streamStatusError
			if errors.As(err, &se) && (se.code == http.StatusForbidden || se.code == http.StatusNotFound ||
				se.code == http.StatusGone || se.code == http.StatusRequestedRangeNotSatisfiable) {
				// A refusal usually means the URL is spent, but a single
				// quick retry catches a transient one before the player
				// resolves a fresh URL.
				if attempt >= 1 {
					return nil, err
				}
				lastErr = err
				continue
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
func (r *rangeReader) fetchChunkOnce(ctx context.Context, from, to int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	setMediaHeaders(req, r.info)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, to))
	resp, err := r.client.Do(req)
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
		b = b[from : to+1]
		return b, nil
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		// bytes <from>-<to>/<total>
		var a, z, total int64
		if n, _ := fmt.Sscanf(cr, "bytes %d-%d/%d", &a, &z, &total); n == 3 {
			if a != from || z != a+int64(len(b))-1 || total < z+1 {
				return nil, fmt.Errorf("stream Content-Range tidak cocok: %s (minta %d-%d)", cr, from, to)
			}
			r.mu.Lock()
			if total > 0 && total != r.size {
				r.size = total
			}
			r.mu.Unlock()
			return b, nil
		}
	}
	return b, nil
}

func (r *rangeReader) chunk(ctx context.Context, idx int64) ([]byte, error) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil, context.Canceled
	}
	if b, ok := r.chunks[idx]; ok {
		r.mu.Unlock()
		return b, nil
	}
	if call, ok := r.inflight[idx]; ok {
		r.mu.Unlock()
		select {
		case <-call.done:
			return call.b, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &chunkFetch{done: make(chan struct{})}
	r.inflight[idx] = call
	r.mu.Unlock()

	b, err := r.fetchChunk(ctx, idx)

	r.mu.Lock()
	call.b, call.err = b, err
	if err == nil && !r.closed {
		r.chunks[idx] = b
		if len(r.chunks) > 16 {
			for k := range r.chunks {
				if k < idx-2 || k > idx+4 {
					delete(r.chunks, k)
				}
			}
		}
	}
	if r.inflight[idx] == call {
		delete(r.inflight, idx)
	}
	close(call.done)
	r.mu.Unlock()
	if err != nil {
		return nil, err
	}

	// Prefetch the next chunk while this one plays.
	r.mu.Lock()
	next := idx + 1
	prefetch := !r.closed && next < r.chunkCount()
	if prefetch {
		_, cached := r.chunks[next]
		_, busy := r.inflight[next]
		prefetch = !cached && !busy
	}
	r.mu.Unlock()
	if prefetch {
		go func() {
			pctx, cancel := context.WithTimeout(r.ctx, 45*time.Second)
			defer cancel()
			_, _ = r.chunk(pctx, next)
		}()
	}
	return b, nil
}

func (r *rangeReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	closed, pos, size := r.closed, r.pos, r.size
	r.mu.Unlock()
	if closed {
		return 0, io.EOF
	}
	if pos >= size {
		return 0, io.EOF
	}
	idx := pos / r.chunkLen
	b, err := r.chunk(r.ctx, idx)
	if err != nil {
		return 0, err
	}
	off := pos % r.chunkLen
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

func (r *rangeReader) Seek(offset int64, whence int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var abs int64
	switch whence {
	case io.SeekStart:
		abs = offset
	case io.SeekCurrent:
		abs = r.pos + offset
	case io.SeekEnd:
		abs = r.size + offset
	default:
		return 0, errors.New("rangeReader: invalid whence")
	}
	if abs < 0 {
		abs = 0
	}
	if abs > r.size {
		abs = r.size
	}
	r.pos = abs
	return abs, nil
}

// Close cancels in-flight range fetches and releases cached chunks.
func (r *rangeReader) Close() error {
	r.mu.Lock()
	r.closed = true
	r.chunks = map[int64][]byte{}
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

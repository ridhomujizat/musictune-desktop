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
	ua       string
	client   *http.Client
	size     int64
	pos      int64
	chunkLen int64

	mu       sync.Mutex
	chunks   map[int64][]byte
	inflight map[int64]bool
	closed   bool
}

func newRangeReader(ctx context.Context, info StreamInfo) (*rangeReader, error) {
	r := &rangeReader{
		url:      info.URL,
		ua:       info.UserAgent,
		client:   &http.Client{Timeout: 60 * time.Second},
		chunkLen: 1 << 20, // 1 MiB
		chunks:   map[int64][]byte{},
		inflight: map[int64]bool{},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	if r.ua != "" {
		req.Header.Set("User-Agent", r.ua)
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return nil, fmt.Errorf("stream HTTP %d", resp.StatusCode)
	}
	// Content-Range: bytes 0-0/4261524
	cr := resp.Header.Get("Content-Range")
	slash := strings.LastIndex(cr, "/")
	if slash < 0 {
		return nil, fmt.Errorf("stream tanpa Content-Range")
	}
	total, err := strconv.ParseInt(cr[slash+1:], 10, 64)
	if err != nil || total <= 0 {
		if info.Size > 0 {
			total = info.Size
		} else {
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
	from := idx * r.chunkLen
	to := from + r.chunkLen - 1
	if to >= r.size {
		to = r.size - 1
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	if r.ua != "" {
		req.Header.Set("User-Agent", r.ua)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, to))
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("stream range HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (r *rangeReader) chunk(ctx context.Context, idx int64) ([]byte, error) {
	r.mu.Lock()
	if b, ok := r.chunks[idx]; ok {
		r.mu.Unlock()
		return b, nil
	}
	r.mu.Unlock()

	b, err := r.fetchChunk(ctx, idx)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.chunks[idx] = b
	r.mu.Unlock()

	// Prefetch the next chunk while this one plays.
	r.mu.Lock()
	next := idx + 1
	prefetch := !r.closed && next < r.chunkCount() && !r.inflight[next]
	if prefetch {
		if _, ok := r.chunks[next]; ok {
			prefetch = false
		}
	}
	if prefetch {
		r.inflight[next] = true
	}
	r.mu.Unlock()
	if prefetch {
		go func() {
			defer func() {
				r.mu.Lock()
				delete(r.inflight, next)
				r.mu.Unlock()
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			if nb, err := r.fetchChunk(ctx, next); err == nil {
				r.mu.Lock()
				if !r.closed {
					r.chunks[next] = nb
				}
				r.mu.Unlock()
			}
		}()
	}
	return b, nil
}

func (r *rangeReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	pos, size := r.pos, r.size
	r.mu.Unlock()
	if pos >= size {
		return 0, io.EOF
	}
	idx := pos / r.chunkLen
	b, err := r.chunk(context.Background(), idx)
	if err != nil {
		return 0, err
	}
	off := pos % r.chunkLen
	if off >= int64(len(b)) {
		return 0, io.EOF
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

// Close releases the chunks kept in memory. The reader stays seekable
// afterwards; closed only stops prefetching.
func (r *rangeReader) Close() error {
	r.mu.Lock()
	r.closed = true
	r.chunks = map[int64][]byte{}
	r.mu.Unlock()
	return nil
}

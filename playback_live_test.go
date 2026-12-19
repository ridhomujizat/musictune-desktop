package main

import (
	"context"
	"io"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/mp4"
)

// TestLiveFullDecode reads a whole stream through the rangeReader and the
// mp4 decoder, to find where long playback breaks.
func TestLiveFullDecode(t *testing.T) {
	if os.Getenv("ARCHIVETUNE_LIVE") == "" {
		t.Skip("set ARCHIVETUNE_LIVE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	it := NewInnerTube()
	info, err := it.Stream(ctx, "JGwWNGJdvx8")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	t.Logf("stream itag=%d size=%d", info.Itag, info.Size)
	rr, err := newRangeReader(ctx, info)
	if err != nil {
		t.Fatalf("rangeReader: %v", err)
	}
	defer rr.Close()
	d, codec, err := audio.NewDecoder(rr)
	if err != nil {
		t.Fatalf("NewDecoder: %v", err)
	}
	t.Logf("decoder %s rate=%d ch=%d len=%d", codec, d.SampleRate(), d.Channels(), d.Len())
	// Read all samples.
	ch := d.Channels()
	buf := make([]float32, 4096*ch)
	var samples int64
	var readErr error
	start := time.Now()
	for {
		n, err := d.Read(buf)
		samples += int64(n)
		if err != nil {
			if err != io.EOF {
				readErr = err
			}
			break
		}
	}
	frames := samples / int64(ch)
	t.Logf("decoded frames=%d (%.1fs of audio) in %s err=%v", frames, float64(frames)/float64(d.SampleRate()), time.Since(start), readErr)
	if readErr != nil {
		t.Errorf("decode error: %v", readErr)
	}
	if l := d.Len(); l > 0 && frames < l-int64(d.SampleRate())*2 {
		t.Errorf("decoded %d frames, expected %d", frames, l)
	}
}

// TestLivePlayToEnd seeks near the end of a song and plays through its last
// seconds, checking that the stream reaches the end cleanly.
func TestLivePlayToEnd(t *testing.T) {
	if os.Getenv("ARCHIVETUNE_LIVE") == "" {
		t.Skip("set ARCHIVETUNE_LIVE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	it := NewInnerTube()
	info, err := it.Stream(ctx, "JGwWNGJdvx8")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	rr, err := newRangeReader(ctx, info)
	if err != nil {
		t.Fatalf("rangeReader: %v", err)
	}
	defer rr.Close()
	pl, err := audio.OpenStream(rr)
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	defer pl.Close()
	dur := pl.Duration()
	t.Logf("duration=%s", dur)
	start := dur - 12*time.Second
	pl.Seek(start)
	ended := make(chan struct{}, 1)
	pl.OnEnd(func() { ended <- struct{}{} })
	pl.SetVolume(0)
	pl.Play()
	select {
	case <-ended:
		t.Logf("ended cleanly: pos=%s err=%v", pl.Position(), pl.Err())
		if err := pl.Err(); err != nil {
			t.Errorf("player error: %v", err)
		}
	case <-time.After(25 * time.Second):
		t.Fatalf("did not end: pos=%s playing=%v err=%v", pl.Position(), pl.Playing(), pl.Err())
	}
}

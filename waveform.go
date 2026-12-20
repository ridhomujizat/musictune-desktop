package main

import (
	"context"
	"io"
	"math"
	"time"

	"github.com/egoist/mygo/audio"
)

// waveBars is how many bars the player pill's waveform shows.
const waveBars = 56

// rmsRangeDB is the widest spread of loudness the bars show, in dB.
const rmsRangeDB = 16

// computeWaveform decodes the song's audio off the UI thread and turns its
// loudness over time into waveBars bar heights, so the waveform follows the
// music. The result is cached per video and published only if the track is
// still the current one when the decode finishes.
func (a *app) computeWaveform(parent context.Context, gen int64, videoID string, info StreamInfo) {
	if parent.Err() != nil {
		return
	}
	a.waveMu.Lock()
	cached, ok := a.waveCache[videoID]
	a.waveMu.Unlock()
	if ok {
		a.post(func() {
			if a.playGen.Load() == gen {
				a.wave.Set(cached)
			}
		})
		return
	}

	heights := a.decodeWaveform(parent, videoID, info)
	if len(heights) == 0 && parent.Err() == nil && a.playGen.Load() == gen {
		// A stream URL can refuse a second reader; try once more.
		select {
		case <-parent.Done():
			return
		case <-time.After(time.Second):
		}
		heights = a.decodeWaveform(parent, videoID, info)
	}
	if len(heights) == 0 || parent.Err() != nil {
		return
	}
	a.waveMu.Lock()
	if len(a.waveCache) > 64 {
		a.waveCache = map[string][]float32{}
	}
	a.waveCache[videoID] = heights
	a.waveMu.Unlock()
	a.post(func() {
		if a.playGen.Load() == gen {
			a.wave.Set(heights)
		}
	})
}

// decodeWaveform reads the whole stream and returns waveBars heights.
func (a *app) decodeWaveform(parent context.Context, videoID string, info StreamInfo) []float32 {
	ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
	defer cancel()
	rr, err := newRangeReader(ctx, info)
	if err != nil {
		return nil
	}
	stop := context.AfterFunc(ctx, func() { _ = rr.Close() })
	defer stop()
	defer rr.Close()
	d, _, err := audio.NewDecoder(rr)
	if err != nil {
		return nil
	}
	windows, err := scanLoudness(d)
	if err != nil || len(windows) == 0 {
		return nil
	}
	heights := waveBarsFrom(windows)
	applyJitter(heights, videoID)
	return heights
}

// applyJitter breaks the smooth loudness curve into the ragged, textured
// bars a real waveform has: each bar keeps its loudness as its ceiling and
// gets its own share of it, deterministic per song.
func applyJitter(h []float32, videoID string) {
	seed := hashID(videoID)
	jitter := make([]float32, len(h))
	var loudest float32
	for i := range h {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		jitter[i] = 0.5 + float32(seed>>40)/float32(1<<24)*0.5
		if v := h[i] * jitter[i]; v > loudest {
			loudest = v
		}
	}
	if loudest <= 0 {
		return
	}
	for i := range h {
		v := h[i] * jitter[i] / loudest
		if v < 0.12 {
			v = 0.12
		}
		h[i] = v
	}
}

// hashID seeds the per-song pseudo-random shapes.
func hashID(videoID string) uint64 {
	seed := uint64(1469598103934665603)
	for i := 0; i < len(videoID); i++ {
		seed = (seed ^ uint64(videoID[i])) * 1099511628211
	}
	if seed == 0 {
		seed = 1
	}
	return seed
}

// scanLoudness decodes the audio and measures the RMS level of each quarter
// second, which tracks how loud the music is far better than peak samples
// that clip at full scale for mastered music.
func scanLoudness(d audio.Decoder) ([]float64, error) {
	rate := d.SampleRate()
	ch := d.Channels()
	if rate <= 0 || ch <= 0 {
		return nil, nil
	}
	win := max(1, rate/4)
	buf := make([]float32, 4096*ch)
	var windows []float64
	var acc float64
	var inWin int
	for {
		n, err := d.Read(buf)
		if n > 0 {
			if n%ch != 0 || n > len(buf) {
				return windows, nil
			}
			for i := 0; i < n; i += ch {
				var s float64
				for c := 0; c < ch; c++ {
					v := float64(buf[i+c])
					s += v * v
				}
				acc += s / float64(ch)
				inWin++
				if inWin == win {
					windows = append(windows, acc/float64(win))
					acc, inWin = 0, 0
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		if n == 0 {
			break
		}
	}
	if inWin > 0 {
		windows = append(windows, acc/float64(inWin))
	}
	return windows, nil
}

// waveBarsFrom folds the per-quarter-second loudness into waveBars heights
// on a dB scale. The quietest bar sits at the bottom and the loudest at the
// top, so every song, however compressed its mastering, shows where it
// gets louder and quieter.
func waveBarsFrom(windows []float64) []float32 {
	powers := make([]float64, waveBars)
	for i := range powers {
		from := i * len(windows) / waveBars
		to := (i + 1) * len(windows) / waveBars
		if to <= from {
			to = from + 1
		}
		if to > len(windows) {
			to = len(windows)
		}
		var sum float64
		for _, w := range windows[from:to] {
			sum += w
		}
		powers[i] = sum / float64(to-from)
	}

	decibels := make([]float64, waveBars)
	hi := math.Inf(-1)
	for i, p := range powers {
		if p > 0 {
			decibels[i] = 10 * math.Log10(p)
			if decibels[i] > hi {
				hi = decibels[i]
			}
		} else {
			decibels[i] = math.Inf(-1)
		}
	}
	if math.IsInf(hi, -1) {
		for i := range powers {
			powers[i] = 0.5
		}
	} else {
		lo := math.Inf(1)
		for _, db := range decibels {
			if !math.IsInf(db, -1) && db < lo {
				lo = db
			}
		}
		// Keep an outlier jump from squashing the rest of the song.
		if lo < hi-rmsRangeDB {
			lo = hi - rmsRangeDB
		}
		for i, db := range decibels {
			if math.IsInf(db, -1) {
				db = lo
			}
			h := 0.5
			if hi > lo {
				h = (db - lo) / (hi - lo)
			}
			h = 0.1 + 0.9*h
			powers[i] = math.Max(0.1, math.Min(1, h))
		}
	}
	out := make([]float32, waveBars)
	for i, p := range powers {
		out[i] = float32(p)
	}
	return out
}

// fallbackWave gives deterministic pseudo-random bars for a song whose
// audio has not been decoded yet, so every track still gets its own shape
// instead of a flat repeating pattern.
func fallbackWave(videoID string) []float32 {
	seed := hashID(videoID)
	out := make([]float32, waveBars)
	for i := range out {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		out[i] = 0.22 + float32(seed>>40)/float32(1<<24)*0.78
	}
	return out
}

// waveHeight is the normalized height (0..1) of one waveform bar: the
// decoded audio's loudness when ready, otherwise a per-song random shape.
func (a *app) waveHeight(idx int) float32 {
	wv := a.wave.Get()
	if len(wv) == 0 {
		wv = fallbackWave(a.current.Get().VideoID)
	}
	if idx < 0 || idx >= len(wv) {
		return 0.2
	}
	return wv[idx]
}

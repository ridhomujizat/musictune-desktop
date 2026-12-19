package main

import (
	"context"
	"io"
	"math"
	"time"

	"github.com/egoist/mygo/audio"
)

// Spectrum tuning, taken from the luvus media-playback-control spectrum
// module: 40 Hz..16 kHz log-spaced bands, -62..-26 dB mapped to 0..1, a
// fast attack and a slower decay so the bars glide instead of snapping.
const (
	spectrumBars = 16
	specFMin     = 40.0
	specFMax     = 16000.0
	specMinDB    = -62.0
	specMaxDB    = -26.0
	specAttack   = 0.55
	specDecay    = 0.80
	specFPS      = 15
	specFFTSize  = 2048
)

// runSpectrum follows the playing song with its own decoder, feeding the
// newest audio into an FFT analyzer, and publishes the bar levels to the
// player pill. It ends when the track changes.
func (a *app) runSpectrum(gen int64, info StreamInfo) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	rr, err := newRangeReader(ctx, info)
	if err != nil {
		return
	}
	defer rr.Close()
	d, _, err := audio.NewDecoder(rr)
	if err != nil {
		return
	}
	rate := float64(d.SampleRate())
	ch := d.Channels()
	if rate <= 0 || ch <= 0 {
		return
	}
	an := newAnalyzer(rate)
	buf := make([]float32, 4096*ch)
	var cur int64 // decoder position in frames
	ended := false
	tick := time.NewTicker(time.Second / specFPS)
	defer tick.Stop()
	for range tick.C {
		if a.playGen.Load() != gen {
			return
		}
		pos := a.position.Get()
		if !a.playing.Get() {
			a.publishSpectrum(gen, an.Silence())
			continue
		}
		want := int64(pos * rate)
		if want < 0 {
			want = 0
		}
		// After a seek, or when the decoder stalls behind the sound, jump.
		if drift := want - cur; drift > int64(rate)/2 || drift < -int64(rate)/2 {
			if d.SetPosition(want) == nil {
				cur = want
				an.Reset()
			}
		}
		limit := want + int64(rate)/10
		for cur < limit && !ended {
			n, err := d.Read(buf)
			if n > 0 {
				frames := n / ch
				mono := make([]float32, frames)
				for i := 0; i < frames; i++ {
					var s float32
					for c := 0; c < ch; c++ {
						s += buf[i*ch+c]
					}
					mono[i] = s / float32(ch)
				}
				an.Write(mono)
				cur += int64(frames)
			}
			if err != nil {
				if err == io.EOF {
					ended = true
				} else {
					cur = 0 // resync on the next tick
				}
				break
			}
		}
		a.publishSpectrum(gen, an.Bars())
	}
}

// publishSpectrum copies the levels and puts them on the UI signal if the
// track is still current.
func (a *app) publishSpectrum(gen int64, levels []float32) {
	cp := append([]float32(nil), levels...)
	a.post(func() {
		if a.playGen.Load() == gen {
			a.spectrum.Set(cp)
		}
	})
}

// analyzer turns a stream of mono samples into spectrumBars normalized bar
// levels from a real FFT.
type analyzer struct {
	rate   float64
	size   int
	window []float64
	ring   []float64
	pos    int
	filled int
	re, im []float32
	edges  []int
	gain   []float32
	bars   []float32
	bitrev []int
	cos    []float32
	sn     []float32
}

func newAnalyzer(rate float64) *analyzer {
	a := &analyzer{
		rate: rate,
		size: specFFTSize,
		ring: make([]float64, specFFTSize),
	}
	a.Reset()
	return a
}

// Reset clears the history and the smoothed bars.
func (a *analyzer) Reset() {
	a.window = make([]float64, a.size)
	for i := range a.window {
		a.window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(a.size-1))
	}
	for i := range a.ring {
		a.ring[i] = 0
	}
	a.pos, a.filled = 0, 0
	a.re = make([]float32, a.size)
	a.im = make([]float32, a.size)
	a.bars = make([]float32, spectrumBars)

	// Log-spaced bands: equal ratio per bar gives bass, mids and treble
	// comparable widths instead of 15 bars of treble.
	a.edges = make([]int, spectrumBars+1)
	a.gain = make([]float32, spectrumBars)
	binHz := a.rate / float64(a.size)
	ratio := math.Pow(specFMax/specFMin, 1/float64(spectrumBars))
	for i := 0; i <= spectrumBars; i++ {
		f := specFMin * math.Pow(ratio, float64(i))
		b := int(math.Round(f / binHz))
		if b < 1 {
			b = 1
		}
		if b > a.size/2 {
			b = a.size / 2
		}
		if i > 0 && b <= a.edges[i-1] {
			b = a.edges[i-1] + 1
		}
		a.edges[i] = b
	}
	for i := 0; i < spectrumBars; i++ {
		lo := specFMin * math.Pow(ratio, float64(i))
		hi := specFMin * math.Pow(ratio, float64(i+1))
		centre := math.Sqrt(lo * hi)
		// Recorded music sheds about 3 dB per octave above 200 Hz, so lift
		// the treble bars to keep them off the floor.
		a.gain[i] = float32(math.Max(0, 3*math.Log2(math.Max(centre, 200)/200)))
	}

	a.bitrev = make([]int, a.size)
	bits := 0
	for 1<<bits < a.size {
		bits++
	}
	for i := 0; i < a.size; i++ {
		r := 0
		for b := 0; b < bits; b++ {
			if i&(1<<b) != 0 {
				r |= 1 << (bits - 1 - b)
			}
		}
		a.bitrev[i] = r
	}
	a.cos = make([]float32, a.size/2)
	a.sn = make([]float32, a.size/2)
	for i := 0; i < a.size/2; i++ {
		a.cos[i] = float32(math.Cos(-2 * math.Pi * float64(i) / float64(a.size)))
		a.sn[i] = float32(math.Sin(-2 * math.Pi * float64(i) / float64(a.size)))
	}
}

// Write appends mono samples. Only the most recent one FFT window is used.
func (a *analyzer) Write(samples []float32) {
	for _, s := range samples {
		a.ring[a.pos] = float64(s)
		a.pos = (a.pos + 1) % a.size
		if a.filled < a.size {
			a.filled++
		}
	}
}

// Bars runs one FFT over the current window and returns the smoothed bars.
func (a *analyzer) Bars() []float32 {
	if a.filled < a.size {
		return a.Silence()
	}
	for i := 0; i < a.size; i++ {
		a.re[i] = float32(a.ring[(a.pos+i)%a.size] * a.window[i])
		a.im[i] = 0
	}
	a.fft()

	targets := make([]float32, spectrumBars)
	for i := range a.bars {
		lo, hi := a.edges[i], a.edges[i+1]
		var power float64
		for b := lo; b < hi; b++ {
			power += float64(a.re[b])*float64(a.re[b]) + float64(a.im[b])*float64(a.im[b])
		}
		power /= float64(hi - lo)
		mag := math.Sqrt(power) / float64(a.size/2)
		db := 20*math.Log10(mag+1e-12) + float64(a.gain[i])
		v := (db - specMinDB) / (specMaxDB - specMinDB)
		targets[i] = float32(math.Max(0, math.Min(1, v)))
	}
	a.applyTargets(targets)
	return a.bars
}

// Silence lets the bars glide toward zero, for silence, pause or the song's
// end.
func (a *analyzer) Silence() []float32 {
	a.applyTargets(nil)
	return a.bars
}

func (a *analyzer) applyTargets(targets []float32) {
	for i := range a.bars {
		var t float32
		if targets != nil {
			t = targets[i]
		}
		if t > a.bars[i] {
			a.bars[i] += (t - a.bars[i]) * specAttack
		} else {
			a.bars[i] = t + (a.bars[i]-t)*specDecay
		}
		if a.bars[i] < 1e-4 {
			a.bars[i] = 0
		}
	}
}

// fft is an in-place iterative radix-2 Cooley-Tukey transform.
func (a *analyzer) fft() {
	n := a.size
	for i := 0; i < n; i++ {
		if j := a.bitrev[i]; j > i {
			a.re[i], a.re[j] = a.re[j], a.re[i]
			a.im[i], a.im[j] = a.im[j], a.im[i]
		}
	}
	for length := 2; length <= n; length <<= 1 {
		step := n / length
		half := length / 2
		for i := 0; i < n; i += length {
			for j, k := 0, 0; j < half; j, k = j+1, k+step {
				c, s := a.cos[k], a.sn[k]
				xr, xi := a.re[i+j+half], a.im[i+j+half]
				tr := xr*c - xi*s
				ti := xr*s + xi*c
				a.re[i+j+half] = a.re[i+j] - tr
				a.im[i+j+half] = a.im[i+j] - ti
				a.re[i+j] += tr
				a.im[i+j] += ti
			}
		}
	}
}

// spectrumLevel is one bar's level (0..1) from the live spectrum, or a
// small idle height when nothing is playing yet.
func (a *app) spectrumLevel(idx int) float32 {
	lv := a.spectrum.Get()
	if idx < 0 || idx >= len(lv) {
		return 0.06
	}
	return lv[idx]
}

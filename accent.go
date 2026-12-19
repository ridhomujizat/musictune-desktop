package main

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"time"

	s "github.com/egoist/mygo/style"
)

// loadAccent reads the cover of the song now playing and stores its
// dominant colour, so the lyrics splash can wear the album's colours.
func (a *app) loadAccent(gen int64, url string) {
	if url == "" {
		return
	}
	key := "accent:" + url
	if v, ok := a.bmpCache.Load(key); ok {
		c := v.([3]uint8)
		a.post(func() {
			if a.playGen.Load() == gen {
				a.accent.Set(c)
			}
		})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36")
	resp, err := a.http.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return
	}
	c := dominantColor(img)
	a.bmpCache.Store(key, c)
	a.post(func() {
		if a.playGen.Load() == gen {
			a.accent.Set(c)
		}
	})
}

// dominantColor samples a cover on a grid and averages it, weighting the
// livelier mid-tone pixels over flat black, white and grey ones so the
// splash picks up the artwork's colour rather than its average grey.
func dominantColor(img image.Image) [3]uint8 {
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return [3]uint8{92, 80, 70}
	}
	const grid = 12
	var sr, sg, sb, wsum float64
	for gy := 0; gy < grid; gy++ {
		for gx := 0; gx < grid; gx++ {
			x := b.Min.X + (gx*b.Dx()+b.Dx()/2)/grid
			y := b.Min.Y + (gy*b.Dy()+b.Dy()/2)/grid
			r16, g16, b16, _ := img.At(x, y).RGBA()
			r, g, bl := float64(r16>>8), float64(g16>>8), float64(b16>>8)
			mx := math.Max(r, math.Max(g, bl))
			mn := math.Min(r, math.Min(g, bl))
			sat := (mx - mn) / 255
			mid := 1 - math.Abs((mx+mn)/2-128)/128
			w := 0.2 + sat*1.1 + mid*0.6
			sr, sg, sb, wsum = sr+r*w, sg+g*w, sb+bl*w, wsum+w
		}
	}
	if wsum == 0 {
		return [3]uint8{92, 80, 70}
	}
	r, g, bl := sr/wsum, sg/wsum, sb/wsum
	// Lift the saturation a little: an average of a cover reads grey, and
	// the splash should clearly wear the artwork's hue.
	lum := 0.299*r + 0.587*g + 0.114*bl
	const boost = 1.45
	r = clamp255F(lum + (r-lum)*boost)
	g = clamp255F(lum + (g-lum)*boost)
	bl = clamp255F(lum + (bl-lum)*boost)
	c := [3]uint8{uint8(r), uint8(g), uint8(bl)}
	// Keep the colour in a range where white text still reads on top.
	mx := uint8(0)
	for _, v := range c {
		if v > mx {
			mx = v
		}
	}
	switch {
	case mx < 96 && mx > 0:
		f := 96 / float32(mx)
		c = [3]uint8{clamp255(float32(c[0]) * f), clamp255(float32(c[1]) * f), clamp255(float32(c[2]) * f)}
	case mx > 200:
		f := 200 / float32(mx)
		c = [3]uint8{clamp255(float32(c[0]) * f), clamp255(float32(c[1]) * f), clamp255(float32(c[2]) * f)}
	}
	return c
}

func clamp255F(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func clamp255(v float32) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// shade darkens an accent colour by f, for splash backgrounds.
func shade(c [3]uint8, f float32) s.Color {
	return s.RGB(clamp255(float32(c[0])*f), clamp255(float32(c[1])*f), clamp255(float32(c[2])*f))
}

// coverURL is the artwork of the song now playing, falling back to the
// video thumbnail when the song row had none.
func coverURL(sc Song) string {
	if sc.Thumbnail != "" {
		return sc.Thumbnail
	}
	return songThumb(sc.VideoID)
}

// isLight tells whether a colour needs dark text on top of it.
func isLight(c [3]uint8) bool {
	lum := 0.299*float32(c[0]) + 0.587*float32(c[1]) + 0.114*float32(c[2])
	return lum > 150
}

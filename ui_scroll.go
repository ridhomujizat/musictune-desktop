package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The app's scroll bars are overlay bars that only show while the page is
// actually scrolling: they slide and fade in smoothly, hold for a moment,
// then slide and fade out. Each scroll container has a state of its own,
// kept by key so the geometry and the scroll position survive rebuilds.

const (
	// scrollBarHold is how long a bar stays after the last scroll before
	// it fades out.
	scrollBarHold = 900 * time.Millisecond
	// scrollBarSlide is how far the bar slides while fading in or out.
	scrollBarSlide = 10
)

var (
	appScrollbarThumb = s.RGBA(27, 24, 21, 0.30)
	splashScrollThumb = s.RGBA(255, 255, 255, 0.36)
	scrollBarMotion   = &ui.Transition{Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true, Pose: true}
	scrollBarIn       = s.Of(s.Enter(s.Opacity(0), s.X(scrollBarSlide)), s.Exit(s.Opacity(0), s.X(scrollBarSlide)))
	scrollBarInH      = s.Of(s.Enter(s.Opacity(0), s.Y(scrollBarSlide)), s.Exit(s.Opacity(0), s.Y(scrollBarSlide)))
)

// scrollBarState is one scroll area's overlay bar: where its content is
// scrolled, and whether the bar is showing.
type scrollBarState struct {
	st     *ui.ScrollState
	vis    *ui.Signal[bool]
	cancel func()
	gen    int
}

// scrollBarFor returns the bar state of key, made the first time.
func (a *app) scrollBarFor(key string) *scrollBarState {
	a.scrollBarsMu.Lock()
	defer a.scrollBarsMu.Unlock()
	if a.scrollBars == nil {
		a.scrollBars = map[string]*scrollBarState{}
	}
	sb, ok := a.scrollBars[key]
	if !ok {
		sb = &scrollBarState{st: ui.NewScrollState(), vis: ui.NewSignal(false)}
		a.scrollBars[key] = sb
	}
	return sb
}

// flashScrollBar shows the bar of sb and holds it for a moment after the
// last scroll, then fades it out on the UI thread (no stray goroutine).
func (a *app) flashScrollBar(c *ui.Context, sb *scrollBarState) {
	if !sb.vis.Peek() {
		sb.vis.Set(true)
	}
	sb.gen++
	gen := sb.gen
	if sb.cancel != nil {
		sb.cancel()
		sb.cancel = nil
	}
	sb.cancel = c.After(scrollBarHold, func() {
		if sb.gen == gen {
			sb.vis.Set(false)
		}
	})
}

// scrollArea is a vertical scroll container with an overlay scroll bar
// that only shows while the page scrolls.
func (a *app) scrollArea(key string, content func()) ui.Element {
	return a.scrollAreaThumb(key, appScrollbarThumb, content)
}

// scrollAreaThumb is scrollArea with its own bar colour, as the lyrics
// splash wears white.
func (a *app) scrollAreaThumb(key string, thumb s.Color, content func()) ui.Element {
	c := ui.Current()
	sb := a.scrollBarFor(key)
	var box ui.Element
	return ui.Box().Ref(&box).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0)).Children(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Scrollbars(false).
			TrackScroll(sb.st).
			OnScroll(func(ev ui.ScrollEvent) bool {
				// Only the vertical wheel scrolls this container; sideways
				// scrolls belong to the rows inside it.
				if ev.DY != 0 {
					a.flashScrollBar(c, sb)
				}
				return false
			}).
			Children(content)
		ui.Show(func() bool { return sb.vis.Get() }, func() {
			a.scrollBarOverlay(sb, &box, thumb)
		})
	})
}

// scrollRow is a horizontally scrolling row, as the shelves are, whose
// overlay bar only shows while it scrolls.
func (a *app) scrollRow(key string, rowStyle s.Attr, content func()) ui.Element {
	c := ui.Current()
	sb := a.scrollBarFor(key)
	var box ui.Element
	return ui.Box().Ref(&box).Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Overflow(s.ScrollX), rowStyle).Scrollbars(false).
			TrackScroll(sb.st).
			OnScroll(func(ev ui.ScrollEvent) bool {
				// Only a sideways scroll moves this row; the wheel going
				// down belongs to the page around it.
				if ev.DX != 0 {
					a.flashScrollBar(c, sb)
				}
				return false
			}).
			Children(content)
		ui.Show(func() bool { return sb.vis.Get() }, func() {
			a.scrollBarHOverlay(sb, &box, appScrollbarThumb)
		})
	})
}

// scrollBarHOverlay is the horizontal bar: an absolute strip along the
// bottom of the scroll row whose thumb follows its scroll position.
func (a *app) scrollBarHOverlay(sb *scrollBarState, box *ui.Element, thumb s.Color) {
	geometry := func() (left, width float32) {
		w := box.Bounds().W
		if w <= 0 {
			return 0, 0
		}
		maxX := sb.st.MaxX()
		if maxX <= 0 {
			return 0, 0
		}
		x := sb.st.X()
		if x < 0 {
			x = 0
		}
		if x > maxX {
			x = maxX
		}
		width = w * w / (w + maxX)
		if width < 28 {
			width = 28
		}
		if width > w {
			width = w
		}
		left = (w - width) * x / maxX
		return left, width
	}
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(12),
		ui.Animate(scrollBarMotion), scrollBarInH).PassThrough(true).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Bottom(3), s.Height(6), s.Radius(3), s.Background(thumb),
			s.Left(func() float32 { left, _ := geometry(); return left }),
			s.Width(func() float32 { _, width := geometry(); return width }))
	})
}

// scrollBarOverlay is the bar itself: an absolute strip on the right of
// the scroll container whose thumb follows the scroll position.
func (a *app) scrollBarOverlay(sb *scrollBarState, box *ui.Element, thumb s.Color) {
	// geometry is the thumb's top and height for the box's viewport.
	geometry := func() (top, height float32) {
		h := box.Bounds().H
		if h <= 0 {
			return 0, 0
		}
		maxY := sb.st.MaxY()
		if maxY <= 0 {
			return 0, 0
		}
		y := sb.st.Y()
		if y < 0 {
			y = 0
		}
		if y > maxY {
			y = maxY
		}
		height = h * h / (h + maxY)
		if height < 28 {
			height = 28
		}
		if height > h {
			height = h
		}
		top = (h - height) * y / maxY
		return top, height
	}
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(2), s.Width(12),
		ui.Animate(scrollBarMotion), scrollBarIn).PassThrough(true).Label("Bar gulir").Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Right(3), s.Width(6), s.Radius(3), s.Background(thumb),
			s.Top(func() float32 { top, _ := geometry(); return top }),
			s.Height(func() float32 { _, height := geometry(); return height })).Label("Bar gulir thumb")
	})
}

package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// marqueeLine is one line of text in a fixed box: short text rests at the
// start, text too long to fit stays clipped and glides left and right
// between soft fades that blend its ends into the background.
func (a *app) marqueeLine(content func() string, txt s.Attr, fade s.Color) ui.Element {
	var clip, label, left ui.Element
	move := ui.NewAnimated(0, ui.Animation{})
	ui.OnCleanup(move.Stop)
	var want string
	ui.Effect(func() { want = content() })
	var lastText string
	var lastWidth, lastClip float32

	ui.Box().Style(s.Width(s.Fill), s.Overflow(s.Clip)).Ref(&clip).Children(func() {
		ui.Row().Style(s.Width(s.MaxContent), s.NoShrink(true), ui.LivePose(ui.AnimatedPose{X: move})).Children(func() {
			ui.Text(content).Ref(&label).Style(txt, s.NoShrink(true), s.NoWrap(true))
		})
		// Left edge fade: shows only once the line has glided left.
		left = ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Width(14)).PassThrough(true)
		left.Draw(func(p *ui.Painter, r ui.Rect) {
			x := move.Peek()
			if x >= 0 {
				return
			}
			alpha := float32(1)
			if x > -12 {
				alpha = -x / 12
			}
			p.FillGradient(r, ui.LinearGradient{From: fade.Alpha(alpha), To: fade.Alpha(0), Angle: 90}, 0)
		})
		ui.Effect(func() {
			move.Get()
			left.Repaint()
		})
		// Right edge fade: harmless over short text, softens long text.
		right := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(14)).PassThrough(true)
		right.Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{From: fade.Alpha(0), To: fade, Angle: 90}, 0)
		})
	})

	// Measure after layout; restart the glide whenever the text or the box
	// width changes.
	ui.AfterFrame(func() {
		if !clip.Valid() || !label.Valid() {
			return
		}
		cw, bw := clip.LayoutBounds().W, label.LayoutBounds().W
		if want == lastText && bw == lastWidth && cw == lastClip {
			return
		}
		lastText, lastWidth, lastClip = want, bw, cw
		move.Stop()
		move.Jump(0)
		if bw <= cw+1 {
			return
		}
		dist := bw - cw
		dur := time.Duration(float64(dist) / 32 * float64(time.Second))
		dur = max(dur, 1500*time.Millisecond)
		dur = min(dur, 9*time.Second)
		move.Play([]ui.Keyframe{
			{At: 0, Value: 0},
			{At: dur, Value: -dist, Ease: ui.EaseInOut},
		}, ui.KeyframeOptions{
			Repeat:      ui.RepeatForever,
			Alternate:   true,
			RepeatDelay: 800 * time.Millisecond,
			NonMotion:   true,
		})
	})
	return clip
}

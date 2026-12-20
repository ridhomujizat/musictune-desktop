package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The right panel: a warm parchment card with a hairline edge, a crisp
// segmented pill, balanced spacing, and animated lyric highlights.

var (
	colPanelCard  = s.Hex("#f1ede7")
	colPanelEdge  = s.RGBA(23, 20, 17, 0.08)
	colPanelTrack = s.RGBA(23, 20, 17, 0.06)
	colPanelHover = s.RGBA(23, 20, 17, 0.06)
	colTabActive  = s.Hex("#ffffff")

	panelCard = s.Of(
		s.Width(304), s.Height(s.Fill), s.MinHeight(0), s.Radius(24),
		s.Background(colPanelCard), s.BorderWidth(1), s.BorderColor(colPanelEdge),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 20, Color: s.RGBA(23, 20, 17, 0.06)}),
		s.Margin(8, 18, 18, 8),
		s.Padding(16, 16, 94, 16), s.Gap(12),
	)
	panelTabTrack = s.Of(
		s.Width(s.Fill), s.Padding(3), s.Gap(2), s.Radius(12),
		s.Background(colPanelTrack), s.Align(s.Center),
	)
	panelTabIdle = s.Of(
		s.Grow(1), s.PaddingY(7), s.Radius(9), s.Background(s.Transparent),
		s.BorderWidth(0), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colInkMute),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
			Colors: true, Shadow: true}),
		s.Hover(s.TextColor(colInk)),
	)
	panelTabOn = s.Of(
		s.Background(colTabActive), s.TextColor(colInk), s.FontWeight(s.Semibold),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 5, Color: s.RGBA(23, 20, 17, 0.10)}),
	)
	panelClearBtn = s.Of(
		s.PaddingX(10), s.PaddingY(5), s.Radius(9), s.Background(s.Transparent),
		s.BorderWidth(0), s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(colInkMute),
		s.Hover(s.Background(colPanelHover), s.TextColor(colInk)),
	)
	panelIconBtn = s.Of(
		s.Width(28), s.Height(28), s.Padding(0), s.Radius(14), s.Background(s.Transparent),
		s.BorderWidth(0), s.TextColor(colInkMute), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(colPanelHover), s.TextColor(colInk)),
	)
	panelRule = s.Of(s.Width(s.Fill), s.Height(1), s.Background(colPanelEdge))

	// Cover art shadow frame inside the Now Playing panel.
	panelCoverFrame = s.Of(
		s.Radius(20), s.AlignSelf(s.Center), s.Cursor(s.CursorPointer),
		s.Shadow(s.BoxShadow{Y: 10, Blur: 24, Color: s.RGBA(23, 20, 17, 0.14)}),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
			Shadow: true, Pose: true}),
		s.Hover(s.Y(-2), s.Shadow(s.BoxShadow{Y: 14, Blur: 28, Color: s.RGBA(23, 20, 17, 0.20)})),
	)

	// The lyrics tab: each line is a calm row that elevates into a crisp
	// white card with an animated gold accent when it is sung.
	lyricScrollAnim = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.EaseInOut}
	lyricLineStyle  = s.Of(
		s.Width(s.Fill), s.FontSize(15), s.LineHeight(1.42), s.Padding(10, 12, 10, 12), s.Radius(14),
		s.FontWeight(s.Medium), s.TextColor(colInkMute), s.Cursor(s.CursorPointer),
		s.BorderWidth(1), s.BorderColor(s.Transparent),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.EaseOut},
			Colors: true, Opacity: true, Shadow: true, Pose: true}),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.45))),
	)
	lyricActiveStyle = s.Of(
		s.Background(s.Hex("#ffffff")), s.TextColor(colInk), s.FontWeight(s.Semibold),
		s.BorderColor(colPanelEdge),
		s.Shadow(s.BoxShadow{Y: 3, Blur: 12, Color: s.RGBA(23, 20, 17, 0.08)}),
		s.X(2),
	)
)

// panelTabButton is one tab of the Antrean / Lirik pill.
func (a *app) panelTabButton(label string, tab int) {
	ui.Button(label).OnClick(func() { a.openPanel(tab) }).Style(panelTabIdle,
		s.When(func() bool { return a.panelTab.Get() == tab }, panelTabOn))
}

package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The right panel's look: a soft warm card with a quiet segmented pill,
// generous spacing and light dividers.

var (
	colPanelCard  = s.Hex("#f5f3f0")
	colPanelEdge  = s.RGBA(27, 24, 21, 0.07)
	colPanelTrack = s.RGBA(27, 24, 21, 0.055)
	colPanelHover = s.RGBA(27, 24, 21, 0.055)
	colTabActive  = s.Hex("#fffefc")

	panelCard = s.Of(
		s.Width(288), s.Height(s.Fill), s.MinHeight(0), s.Radius(24),
		s.Background(colPanelCard), s.BorderWidth(1), s.BorderColor(colPanelEdge),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 14, Color: s.RGBA(27, 24, 21, 0.05)}),
		s.Margin(6, 18, 18, 6),
		s.Padding(16, 16, 96, 16), s.Gap(12),
	)
	panelTabTrack = s.Of(
		s.Width(s.Fill), s.Padding(3), s.Gap(2), s.Radius(12),
		s.Background(colPanelTrack), s.Align(s.Center),
	)
	panelTabIdle = s.Of(
		s.Grow(1), s.PaddingY(7), s.Radius(9), s.Background(s.Transparent),
		s.BorderWidth(0), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colInkMute),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Hover(s.TextColor(colInk)),
	)
	panelTabOn = s.Of(
		s.Background(colTabActive), s.TextColor(colInk), s.FontWeight(s.Semibold),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(27, 24, 21, 0.10)}),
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

	// The lyrics tab: each line is a quiet row that lights up as a soft
	// white card while it is sung; colors, shadow and slide animate as the
	// highlight moves from line to line.
	lyricScrollAnim = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.EaseInOut}
	lyricLineStyle  = s.Of(
		s.FontSize(16), s.LineHeight(1.42), s.Padding(10, 12, 10, 12), s.Radius(14),
		s.FontWeight(s.Medium), s.TextColor(colInkMute),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.EaseOut},
			Colors: true, Opacity: true, Shadow: true, Pose: true}),
	)
	lyricActiveStyle = s.Of(
		s.Background(s.Hex("#fffefc")), s.TextColor(colInk), s.FontWeight(s.Semibold),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(27, 24, 21, 0.08)}),
		s.X(2),
	)

	// Up next cards stack like a deck: each card tucks its top edge under
	// the one before and lifts with its shadow when hovered.
	queueCard = s.Of(
		s.Width(s.Fill), s.Padding(6, 10, 6, 10), s.Gap(8), s.Align(s.Center), s.Radius(16),
		s.Background(s.Hex("#fffefc")), s.BorderWidth(1), s.BorderColor(s.RGBA(27, 24, 21, 0.06)),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 6, Color: s.RGBA(27, 24, 21, 0.07)}),
		s.Margin(-8, 0, 0, 0),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
			Colors: true, Shadow: true, Pose: true}),
		s.Hover(s.Y(-3), s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.RGBA(27, 24, 21, 0.12)})),
	)
)

// panelTabButton is one tab of the Antrean / Lirik pill.
func (a *app) panelTabButton(label string, tab int) {
	ui.Button(label).OnClick(func() { a.openPanel(tab) }).Style(panelTabIdle,
		s.When(func() bool { return a.panelTab.Get() == tab }, panelTabOn))
}

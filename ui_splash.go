package main

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Styles for the full-window lyrics splash: white ink on the album's
// colour.
var (
	splashCloseBtn = s.Of(s.Width(34), s.Height(34), s.Padding(0), s.Radius(17),
		s.Background(s.RGBA(255, 255, 255, 0.14)), s.BorderWidth(0), s.TextColor(s.Hex("#ffffff")),
		s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.26))))
	splashIconBtn = s.Of(s.Width(42), s.Height(42), s.Padding(0), s.Radius(21), s.Background(s.Transparent),
		s.BorderWidth(0), s.TextColor(s.Hex("#ffffff")), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.16))))
	splashPlayBtn = s.Of(s.Width(52), s.Height(52), s.Padding(0), s.Radius(26), s.Background(s.Hex("#ffffff")),
		s.BorderWidth(0), s.TextColor(s.Hex("#1b1815")), s.FontWeight(s.Bold), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(s.Hex("#f1ece6"))))
	splashBtn = s.Of(s.PaddingX(14), s.PaddingY(8), s.Radius(14), s.Background(s.RGBA(255, 255, 255, 0.16)),
		s.BorderWidth(0), s.TextColor(s.Hex("#ffffff")), s.FontSize(12), s.FontWeight(s.Semibold),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.28))))

	// Up next under the artwork: the next song on a glass card with two
	// narrower layers behind it, as a tidy deck.
	splashDeckCard = s.Of(
		s.Width(s.Fill), s.Padding(9, 12, 9, 12), s.Gap(10), s.Align(s.Center), s.Radius(16),
		s.Background(s.RGBA(255, 255, 255, 0.13)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.18)),
		s.Cursor(s.CursorPointer),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
			Colors: true, Shadow: true, Pose: true}),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.22)), s.Y(-2),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Color: s.RGBA(0, 0, 0, 0.22)})),
	)
	splashDeckLayer1 = s.Of(
		s.Width(276), s.Height(9), s.Radius(5), s.AlignSelf(s.Center),
		s.Background(s.RGBA(255, 255, 255, 0.11)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.12)),
	)
	splashDeckLayer2 = s.Of(
		s.Width(252), s.Height(9), s.Radius(5), s.AlignSelf(s.Center),
		s.Background(s.RGBA(255, 255, 255, 0.07)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.09)),
	)
	splashLineAnim   = ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut}
	splashScrollAnim = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.EaseInOut}
)

// splashOpen switches the window to the lyrics splash.
func (a *app) splashOpen() {
	a.lyricsMode.Set(true)
}

// lyricsSplash covers the whole window with the song's lyrics on the
// artwork's colour: cover, title and transport on the left, large synced
// lyrics on the right.
func (a *app) lyricsSplash() {
	lyr := ui.NewAsync(func() Song { return a.current.Get() }, a.fetchLyrics)
	bg := ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(50))
	bg.Draw(func(p *ui.Painter, r ui.Rect) {
		c := a.accent.Peek()
		p.FillGradient(r, ui.LinearGradient{From: shade(c, 1.0), To: shade(c, 0.5), Angle: 160}, 0)
	})
	ui.Effect(func() {
		a.accent.Get()
		bg.Repaint()
	})
	bg.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 24, 10, 24), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Height(30)).DragWindow().Children(func() {
				ui.Text("Lirik").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.6)))
			})
			ui.Button("").OnClick(func() { a.lyricsMode.Set(false) }).Style(splashCloseBtn).
				Label("Tutup lirik").Tooltip("Tutup lirik").Children(func() {
				ui.Icon(iconClose).Style(s.Width(17), s.Height(17))
			})
		})
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(6, 44, 24, 44), s.Gap(44),
			s.Align(s.Center)).Children(func() {
			a.splashArt()
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Gap(12)).Children(func() {
				ui.Show(func() bool { return a.current.Get().VideoID != "" }, func() {
					ui.Errored(func(err error, reset func()) { a.splashError(err, reset) }, func() {
						ui.Loading(func() { a.splashMessage("Memuat lirik…") }, func() {
							a.scrollAreaThumb("splash", splashScrollThumb, func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20, 120, 60), s.Gap(18), s.Align(s.Center)).Children(func() {
									ui.Show(func() bool { return lyr.Get().Source != "" }, func() {
										ui.Text(func() string { return "Lirik • " + lyr.Get().Source }).
											Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.5)))
									})
									ui.For(func() []LyricLine { return lyr.Get().Lines }, func(l LyricLine) int { return l.Index },
										func(l LyricLine) {
											a.splashLyricLine(l, lyr)
										})
								})
							}).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
						})
					})
				}, func() {
					a.splashMessage("Putar lagu untuk melihat liriknya.")
				})
			})
		})
	})
}

// splashArt is the cover, song info and transport beside the lyrics.
func (a *app) splashArt() {
	ui.Column().Style(s.Width(300), s.MinWidth(0), s.Gap(20), s.Align(s.Center)).Children(func() {
		a.coverOf(func() string { return a.current.Get().Thumbnail }, 280, 280, 22)
		ui.Column().Style(s.Align(s.Center), s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Text(func() string {
				if sc := a.current.Get(); sc.Title != "" {
					return sc.Title
				}
				return "Belum ada lagu"
			}).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")),
				s.TextAlign(s.Center), s.SingleLine(true), s.MaxWidth(300))
			ui.Text(func() string {
				if msg := a.errMsg.Get(); msg != "" {
					return msg
				}
				if sc := a.current.Get(); sc.Artists != "" {
					return sc.Artists
				}
				return "Pilih lagu untuk mulai"
			}).Style(s.FontSize(14), s.TextColor(s.RGBA(255, 255, 255, 0.72)),
				s.TextAlign(s.Center), s.SingleLine(true), s.MaxWidth(300))
		})
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Button("").OnClick(a.prev).Style(splashIconBtn).Label("Sebelumnya").Tooltip("Sebelumnya").Children(func() {
				ui.Icon(iconPrev).Style(s.Width(20), s.Height(20))
			})
			ui.Button("").OnClick(a.togglePlay).Style(splashPlayBtn).Label(func() string {
				if a.playing.Get() {
					return "Jeda"
				}
				return "Putar"
			}).Children(func() {
				ui.Show(func() bool { return a.buffering.Get() }, func() {
					ui.Text("…").Style(s.FontSize(16), s.FontWeight(s.Bold))
				}, func() {
					ui.Show(func() bool { return a.playing.Get() }, func() {
						ui.Icon(iconPause).Style(s.Width(18), s.Height(18))
					}, func() {
						ui.Icon(iconPlay).Style(s.Width(18), s.Height(18))
					})
				})
			})
			ui.Button("").OnClick(a.next).Style(splashIconBtn).Label("Berikutnya").Tooltip("Berikutnya").Children(func() {
				ui.Icon(iconNext).Style(s.Width(20), s.Height(20))
			})
		})
		a.splashUpNext()
	})
}

// splashUpNext is the tidy deck of upcoming songs under the artwork: the
// next song on a glass card, with two narrower layers peeking out below
// it as the rest of the stack.
func (a *app) splashUpNext() {
	ui.Show(func() bool { return len(a.upNext()) > 0 }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("Up next").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.78)))
				ui.Text(func() string { return fmt.Sprintf("%d lagu di antrean", len(a.upNext())) }).
					Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.5)))
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
				ui.For(func() []QueueItem { return firstN(a.upNext(), 1) }, func(q QueueItem) int { return q.ID }, func(q QueueItem) {
					a.splashDeckCard(q)
				})
				ui.Show(func() bool { return len(a.upNext()) > 1 }, func() {
					ui.Box().Style(splashDeckLayer1).PassThrough(true)
				})
				ui.Show(func() bool { return len(a.upNext()) > 2 }, func() {
					ui.Box().Style(splashDeckLayer2).PassThrough(true)
				})
			})
		})
	})
}

// splashDeckCard is the front card of the splash's up next deck: the next
// song in the queue.
func (a *app) splashDeckCard(q QueueItem) {
	ui.Row().Style(splashDeckCard).OnClick(func() { a.jumpToQueueItem(q.ID) }).Children(func() {
		a.cover(q.Song.Thumbnail, 40, 40, 10)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(q.Song.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Hex("#ffffff")), s.SingleLine(true))
			ui.Text(q.Song.Artists).Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.64)), s.SingleLine(true))
		})
		if q.Song.Duration > 0 {
			ui.Text(fmtDuration(float64(q.Song.Duration))).Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.55)))
		}
	})
}

// splashLyricLine draws one lyric line big; the line being sung is bold
// white and kept in view, pressing a synced line seeks to it.
func (a *app) splashLyricLine(l LyricLine, lyr *ui.Async[Lyrics]) {
	active := func() bool {
		got := lyr.Get()
		if !got.Synced {
			return false
		}
		posMs := int64(a.position.Get() * 1000)
		cur := -1
		for _, x := range got.Lines {
			if x.TimeMs >= 0 && x.TimeMs <= posMs {
				cur = x.Index
			}
		}
		return cur == l.Index
	}
	var el ui.Element
	ui.Box().Style(s.Cursor(s.CursorPointer), s.Padding(4, 12, 4, 12), s.Radius(12), s.MaxWidth(820),
		s.AlignSelf(s.Center)).Ref(&el).
		OnClick(func() {
			got := lyr.Get()
			if got.Synced && l.TimeMs > 0 {
				a.seekTo(float64(l.TimeMs) / 1000)
			}
		}).
		Children(func() {
			ui.Text(l.Text).Style(
				s.FontSize(30), s.LineHeight(1.3), s.TextAlign(s.Center),
				s.FontWeight(s.Medium),
				ui.Animate(&ui.Transition{Animation: splashLineAnim, Colors: true, Opacity: true, Pose: true}),
				s.When(func() bool { return active() }, s.FontWeight(s.Bold)),
				s.TextColor(func() s.Color {
					got := lyr.Get()
					if got.Synced {
						if active() {
							return s.Hex("#ffffff")
						}
						return s.RGBA(255, 255, 255, 0.52)
					}
					return s.RGBA(255, 255, 255, 0.86)
				}),
			)
		})
	ui.Watch(active, func(on, _ bool) {
		if on && el.Valid() {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &splashScrollAnim})
		}
	})
}

func (a *app) splashMessage(msg string) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(msg).Style(s.FontSize(16), s.TextColor(s.RGBA(255, 255, 255, 0.7)),
			s.TextAlign(s.Center), s.MaxWidth(420))
	})
}

func (a *app) splashError(err error, reset func()) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Text("Lirik tidak tersedia").Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
		ui.Text(err.Error()).Style(s.FontSize(13), s.TextColor(s.RGBA(255, 255, 255, 0.7)),
			s.TextAlign(s.Center), s.MaxWidth(480))
		ui.Button("Coba lagi").OnClick(reset).Style(splashBtn)
	})
}

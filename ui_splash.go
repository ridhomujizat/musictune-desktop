package main

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Full-window lyrics splash: deep, moody album-tinted backdrop with large,
// high-contrast active lyrics and a clean scrollable Up next deck.
var (
	splashCloseBtn = s.Of(s.Width(36), s.Height(36), s.Padding(0), s.Radius(18),
		s.Background(s.RGBA(255, 255, 255, 0.12)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
		s.TextColor(s.Hex("#ffffff")), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.24))))
	splashIconBtn = s.Of(s.Width(42), s.Height(42), s.Padding(0), s.Radius(21), s.Background(s.Transparent),
		s.BorderWidth(0), s.TextColor(s.RGBA(255, 255, 255, 0.88)), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14)), s.TextColor(s.Hex("#ffffff"))))
	splashPlayBtn = s.Of(s.Width(54), s.Height(54), s.Padding(0), s.Radius(27), s.Background(s.Hex("#ffffff")),
		s.BorderWidth(0), s.TextColor(s.Hex("#171411")), s.FontWeight(s.Bold), s.Align(s.Center), s.Justify(s.Center),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.35)}),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
			Colors: true, Pose: true}),
		s.Hover(s.Background(s.Hex("#f5f1ea")), s.Scale(1.04)))
	splashBtn = s.Of(s.PaddingX(16), s.PaddingY(9), s.Radius(14),
		s.Background(s.RGBA(255, 255, 255, 0.14)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
		s.TextColor(s.Hex("#ffffff")), s.FontSize(12), s.FontWeight(s.Semibold),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.24))))

	// Up next cards under the artwork: clean separated frosted glass cards
	// inside a scrolling container so nothing overlaps or clips.
	splashDeckCard = s.Of(
		s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(10), s.Align(s.Center), s.Radius(15),
		s.Background(s.RGBA(255, 255, 255, 0.08)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
		s.Cursor(s.CursorPointer),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
			Colors: true, Shadow: true, Pose: true}),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.17)), s.BorderColor(s.RGBA(255, 255, 255, 0.22)),
			s.Y(-2), s.Shadow(s.BoxShadow{Y: 8, Blur: 18, Color: s.RGBA(0, 0, 0, 0.30)})),
	)
	splashLineAnim   = ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut}
	splashScrollAnim = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.EaseInOut}
)

// splashOpen switches the window to the lyrics splash.
func (a *app) splashOpen() {
	a.lyricsMode.Set(true)
}

// lyricsSplash covers the whole window with the song's lyrics on a deep,
// darkened gradient taken from the album's dominant colour.
func (a *app) lyricsSplash() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.lyricsMode.Set(false)
	})
	lyr := ui.NewAsync(func() Song { return a.current.Get() }, a.fetchLyrics)
	activeIdx := ui.NewMemo(func() int {
		got := lyr.Get()
		if !got.Synced {
			return -1
		}
		posMs := int64(a.position.Get() * 1000)
		cur := -1
		for _, x := range got.Lines {
			if x.TimeMs >= 0 && x.TimeMs <= posMs {
				cur = x.Index
			}
		}
		return cur
	})
	bg := ui.Column().Style(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(50),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut},
			Opacity: true, Pose: true}),
		s.Enter(s.Opacity(0), s.Y(18)), s.Exit(s.Opacity(0), s.Y(18)),
	)
	bg.Draw(func(p *ui.Painter, r ui.Rect) {
		c := a.accent.Peek()
		// Darker moody album gradient with a soft ambient glow behind the cover.
		p.FillGradient(r, ui.LinearGradient{
			From:  shade(c, 0.34),
			To:    shade(c, 0.10),
			Angle: 155,
			Oklab: true,
		}, 0)
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.22, Y: 0.28},
			Radius: r.W * 0.55,
			Stops: []ui.GradientStop{
				{At: 0, Color: shade(c, 0.48).Alpha(0.42)},
				{At: 1, Color: shade(c, 0.10).Alpha(0)},
			},
			Oklab: true,
		}, 0)
	})
	ui.Effect(func() {
		a.accent.Get()
		bg.Repaint()
	})
	bg.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(16, 28, 10, 84), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Height(30), s.Gap(8), s.Align(s.Center)).DragWindow().Children(func() {
				ui.Icon(iconMic).Style(s.Width(14), s.Height(14), s.TextColor(s.RGBA(255, 255, 255, 0.65)))
				ui.Text("Lirik").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.72)))
			})
			ui.Text("ESC").Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.42)),
				s.PaddingX(8), s.PaddingY(4), s.Radius(6), s.Background(s.RGBA(255, 255, 255, 0.08)))
			ui.Button("").OnClick(func() { a.lyricsMode.Set(false) }).Style(splashCloseBtn).
				Label("Tutup lirik").Tooltip("Tutup lirik (Esc)").Children(func() {
				ui.Icon(iconClose).Style(s.Width(16), s.Height(16))
			})
		})
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(8, 44, 24, 44), s.Gap(48),
			s.Align(s.Stretch)).Children(func() {
			a.splashArt()
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Gap(8)).Children(func() {
				ui.Show(func() bool { return a.current.Get().VideoID != "" }, func() {
					ui.Errored(func(err error, reset func()) { a.splashError(err, reset) }, func() {
						ui.Loading(func() { a.splashMessage("Memuat lirik…") }, func() {
							a.scrollAreaThumb("splash", splashScrollThumb, func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(36, 28, 120, 28), s.Gap(22), s.Align(s.Center)).Children(func() {
									ui.Show(func() bool { return lyr.Get().Source != "" }, func() {
										ui.Text(func() string { return "Lirik • " + lyr.Get().Source }).
											Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.52)),
												s.PaddingX(12), s.PaddingY(4), s.Radius(10), s.Background(s.RGBA(255, 255, 255, 0.08)))
									})
									ui.For(func() []LyricLine { return lyr.Get().Lines }, func(l LyricLine) int { return l.Index },
										func(l LyricLine) {
											a.splashLyricLine(l, lyr, activeIdx)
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

// splashArt is the cover, song info, transport and scrollable Up next deck
// beside the lyrics.
func (a *app) splashArt() {
	ui.Column().Style(s.Width(308), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Gap(16), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Radius(22), s.Shadow(s.BoxShadow{Y: 16, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)})).Children(func() {
			a.coverOf(func() string { return a.current.Get().Thumbnail }, 240, 240, 22)
		})
		ui.Column().Style(s.Align(s.Center), s.Gap(4), s.Width(s.Fill)).Children(func() {
			ui.Text(func() string {
				if sc := a.current.Get(); sc.Title != "" {
					return sc.Title
				}
				return "Belum ada lagu"
			}).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")),
				s.TextAlign(s.Center), s.MaxLines(2), s.MaxWidth(300))
			ui.Text(func() string {
				if msg := a.errMsg.Get(); msg != "" {
					return msg
				}
				if sc := a.current.Get(); sc.Artists != "" {
					return sc.Artists
				}
				return "Pilih lagu untuk mulai"
			}).Style(s.FontSize(13), s.TextColor(s.RGBA(255, 255, 255, 0.68)),
				s.TextAlign(s.Center), s.SingleLine(true), s.MaxWidth(300))
		})
		// Slim inline progress bar inside the splash.
		a.splashProgress()
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Button("").OnClick(a.toggleShuffle).Style(splashIconBtn,
				s.When(func() bool { return a.shuffle.Get() }, s.TextColor(colAccent))).
				Label("Acak").Tooltip("Acak").Children(func() {
				ui.Icon(iconShuffle).Style(s.Width(17), s.Height(17))
			})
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
						ui.Icon(iconPause).Style(s.Width(19), s.Height(19))
					}, func() {
						ui.Icon(iconPlay).Style(s.Width(19), s.Height(19))
					})
				})
			})
			ui.Button("").OnClick(a.next).Style(splashIconBtn).Label("Berikutnya").Tooltip("Berikutnya").Children(func() {
				ui.Icon(iconNext).Style(s.Width(20), s.Height(20))
			})
			ui.Show(func() bool { return a.current.Get().VideoID != "" }, func() {
				ui.Button("").OnClick(func() { a.toggleFavorite(a.current.Peek()) }).Style(splashIconBtn).
					Label("Suka").Tooltip("Suka").Children(func() {
					ui.Show(func() bool { return a.isFavorite(a.current.Get().VideoID) }, func() {
						ui.Icon(iconHeartFilled).Style(s.Width(17), s.Height(17), s.TextColor(colAccent))
					}, func() {
						ui.Icon(iconHeart).Style(s.Width(17), s.Height(17))
					})
				})
			})
		})
		a.splashUpNext()
	})
}

// splashProgress is a thin interactive seek bar inside the lyrics splash.
func (a *app) splashProgress() {
	var bar ui.Element
	dragging := false
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		bar = ui.Box().Style(s.Width(s.Fill), s.Height(14), s.Cursor(s.CursorPointer)).
			OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button != 0 {
						return
					}
					dragging = true
				case ui.PointerMove:
					if !dragging {
						return
					}
				case ui.PointerRelease, ui.PointerCancel:
					dragging = false
					return
				default:
					return
				}
				if w := bar.Bounds().W; w > 0 {
					a.seekFraction(float64(ev.X / w))
				}
			})
		bar.Draw(func(p *ui.Painter, r ui.Rect) {
			frac := float32(a.seekFrac.Peek())
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			y := r.Y + r.H/2 - 2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 4}, s.RGBA(255, 255, 255, 0.16), 2)
			if frac > 0 {
				p.Fill(ui.Rect{X: r.X, Y: y, W: max(4, r.W*frac), H: 4}, s.RGBA(255, 255, 255, 0.90), 2)
			}
			p.Fill(ui.Rect{X: r.X + r.W*frac - 5, Y: r.Y + r.H/2 - 5, W: 10, H: 10}, s.Hex("#ffffff"), 5)
		})
		ui.Effect(func() {
			a.seekFrac.Get()
			bar.Repaint()
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(func() string { return fmtDuration(a.position.Get()) }).
				Style(s.FontSize(10), s.TextColor(s.RGBA(255, 255, 255, 0.54)))
			ui.Text(func() string { return fmtDuration(a.duration.Get()) }).
				Style(s.FontSize(10), s.TextColor(s.RGBA(255, 255, 255, 0.54)))
		})
	})
}

// splashUpNext is the scrollable deck of upcoming songs under the artwork.
func (a *app) splashUpNext() {
	ui.Show(func() bool { return len(a.upNext()) > 0 }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(120), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 4, 0, 4), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("Up next").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(255, 255, 255, 0.80)))
				ui.Text(func() string { return fmt.Sprintf("%d berikutnya", len(a.upNext())) }).
					Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.48)))
			})
			a.scrollAreaThumb("splash-upnext", splashScrollThumb, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(2, 4, 8, 2), s.Gap(8)).Children(func() {
					ui.For(func() []QueueItem { return a.upNext() }, func(q QueueItem) int { return q.ID }, func(q QueueItem) {
						a.splashDeckCard(q)
					})
				})
			}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		})
	})
}

// splashDeckCard is one card of the splash's up next deck.
func (a *app) splashDeckCard(q QueueItem) {
	ui.Row().Style(splashDeckCard).OnClick(func() { a.jumpToQueueItem(q.ID) }).Children(func() {
		a.cover(q.Song.Thumbnail, 40, 40, 10)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(q.Song.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Hex("#ffffff")), s.SingleLine(true))
			ui.Text(q.Song.Artists).Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.60)), s.SingleLine(true))
		})
		if q.Song.Duration > 0 {
			ui.Text(fmtDuration(float64(q.Song.Duration))).Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.50)))
		}
	})
}

// splashLyricLine draws one lyric line large; the active line stands out
// clearly bigger and brighter against the darker backdrop.
func (a *app) splashLyricLine(l LyricLine, lyr *ui.Async[Lyrics], activeIdx *ui.Memo[int]) {
	active := func() bool {
		return activeIdx.Get() == l.Index
	}
	var el ui.Element
	ui.Box().Style(s.Cursor(s.CursorPointer), s.Padding(6, 18, 6, 18), s.Radius(14), s.MaxWidth(820),
		s.AlignSelf(s.Center),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.06)))).Ref(&el).
		OnClick(func() {
			got := lyr.Peek()
			if got.Synced && l.TimeMs >= 0 {
				a.seekTo(float64(l.TimeMs) / 1000)
			}
		}).
		Children(func() {
			ui.Text(l.Text).Style(
				// Clearly larger active line vs calm smaller inactive lines.
				s.FontSize(func() float32 {
					if !lyr.Get().Synced {
						return 26
					}
					if active() {
						return 42
					}
					return 22
				}),
				s.LineHeight(1.26), s.TextAlign(s.Center),
				s.FontWeight(s.Medium),
				ui.Animate(&ui.Transition{Animation: splashLineAnim, Colors: true, Opacity: true, Pose: true}),
				s.When(active, s.FontWeight(s.Bold)),
				s.TextColor(func() s.Color {
					if lyr.Get().Synced {
						if active() {
							return s.Hex("#ffffff")
						}
						return s.RGBA(255, 255, 255, 0.34)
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
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(iconMic).Style(s.Width(28), s.Height(28), s.TextColor(s.RGBA(255, 255, 255, 0.45)))
		ui.Text(msg).Style(s.FontSize(16), s.TextColor(s.RGBA(255, 255, 255, 0.68)),
			s.TextAlign(s.Center), s.MaxWidth(420))
	})
}

func (a *app) splashError(err error, reset func()) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Text("Lirik tidak tersedia").Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
		ui.Text(err.Error()).Style(s.FontSize(13), s.TextColor(s.RGBA(255, 255, 255, 0.66)),
			s.TextAlign(s.Center), s.MaxWidth(480))
		ui.Button("Coba lagi").OnClick(reset).Style(splashBtn)
	})
}

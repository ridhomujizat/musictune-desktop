package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// navPill is the pill button used for category chips, speed dial
// shortcuts and library tabs; navPillActive marks the selected one.
var (
	navPill = s.Of(
		s.PaddingX(14), s.PaddingY(8), s.Radius(14), s.Background(colCard),
		s.BorderWidth(1), s.BorderColor(colEdge),
		s.TextColor(colInk), s.FontSize(12), s.FontWeight(s.Medium),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
			Colors: true, Shadow: true}),
		s.Hover(s.Background(colHoverRow), s.BorderColor(colEdgeStrong)),
	)
	navPillActive = s.Of(
		s.Background(colInk), s.TextColor(s.Hex("#fffdf9")), s.BorderColor(colInk),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(23, 20, 17, 0.16)}),
		s.Hover(s.Background(s.Hex("#2e2923")), s.BorderColor(s.Hex("#2e2923"))),
	)
)

// homeChipsRow is the row of category chips that filter the home feed.
func (a *app) homeChipsRow(home *ui.Async[HomePage]) {
	ui.Show(func() bool { return len(home.Get().Chips) > 0 }, func() {
		a.scrollRow("home-chips", s.Of(s.Gap(8), s.PaddingBottom(4), s.Align(s.Center)), func() {
			a.chipPill(Chip{Title: "Semua"})
			ui.For(func() []Chip { return home.Get().Chips }, func(c Chip) string { return c.Title }, func(c Chip) {
				a.chipPill(c)
			})
		})
	})
}

func (a *app) chipPill(c Chip) {
	ui.Button(c.Title).OnClick(func() { a.homeChip.Set(c) }).Style(navPill,
		s.When(func() bool { return a.homeChip.Get().Title == c.Title }, navPillActive))
}

// homeSpeedDial is the row of quick discovery shortcuts on the home page.
func (a *app) homeSpeedDial() {
	items := []struct {
		label string
		icon  *ui.SVG
		goTo  func()
	}{
		{"Explore", iconCompass, func() { a.navigate(route{Page: "explore"}) }},
		{"Moods & genres", iconSparkles, func() { a.navigate(route{Page: "moods"}) }},
		{"Charts", iconChart, func() { a.navigate(route{Page: "browse", ID: "FEmusic_charts"}) }},
		{"New releases", iconMusic, func() { a.navigate(route{Page: "browse", ID: "FEmusic_new_releases"}) }},
		{"Statistik", iconStats, func() { a.navigate(route{Page: "stats"}) }},
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		for _, it := range items {
			it := it
			ui.Button("").OnClick(it.goTo).Style(navPill, s.Gap(8), s.Align(s.Center),
				s.Background(colSoft), s.BorderColor(s.Transparent),
				s.Hover(s.Background(colCard), s.BorderColor(colEdge))).Label(it.label).Children(func() {
				ui.Icon(it.icon).Style(s.Width(14), s.Height(14), s.TextColor(colInkSub))
				ui.Text(it.label).Style(s.NoWrap(true))
			})
		}
	})
}

func (a *app) navPillButton(nb NavButton) ui.Element {
	return ui.Button(nb.Title).OnClick(func() { a.openNav(nb) }).Style(navPill)
}

func isExploreShortcut(nb NavButton) bool {
	switch nb.BrowseID {
	case "FEmusic_new_releases", "FEmusic_charts", "FEmusic_moods_and_genres":
		return true
	}
	return false
}

// explorePage is the desktop version of ArchiveTune's Explore screen.
func (a *app) explorePage() {
	explore := ui.NewAsync(func() int { return a.authGen.Get() }, func(ctx context.Context, _ int) (ExplorePage, error) {
		return a.fetchExplore(ctx)
	})
	ui.Column().Style(pageRoot).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
				ui.Loading(func() { a.loadingView("Memuat explore…") }, func() {
					a.scrollArea("explore", func() {
						ui.Column().Style(s.Padding(12, 28, 112, 28), s.Gap(26)).Children(func() {
							ui.Column().Style(s.Gap(4)).Children(func() {
								ui.Text("Explore").Style(pageTitle)
								ui.Text("Temukan rilis baru, tangga lagu, dan suasana hati.").Style(mutedOnCard)
							})
							a.exploreDiscovery(explore)
						})
					}).Style(s.Grow(1), s.Width(s.Fill))
				})
			})
		})
	})
}

// splitExploreNav sorts Explore buttons into the page shortcuts and the
// mood/genre buttons.
func splitExploreNav(buttons []NavButton) (shortcuts, moods []NavButton) {
	for _, nb := range buttons {
		if isExploreShortcut(nb) {
			shortcuts = append(shortcuts, nb)
		} else {
			moods = append(moods, nb)
		}
	}
	return shortcuts, moods
}

// exploreDiscovery renders an ExplorePage's buttons and shelves.
func (a *app) exploreDiscovery(explore *ui.Async[ExplorePage]) {
	ui.Show(func() bool {
		shortcuts, _ := splitExploreNav(explore.Get().Moods)
		return len(shortcuts) > 0
	}, func() {
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			ui.For(func() []NavButton {
				shortcuts, _ := splitExploreNav(explore.Get().Moods)
				return shortcuts
			}, func(nb NavButton) string { return nb.Title }, func(nb NavButton) {
				a.navPillButton(nb)
			})
		})
	})
	ui.Show(func() bool {
		_, moods := splitExploreNav(explore.Get().Moods)
		return len(moods) > 0
	}, func() {
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Text("Moods & genres").Style(sectionTitle)
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				ui.For(func() []NavButton {
					_, moods := splitExploreNav(explore.Get().Moods)
					return moods
				}, func(nb NavButton) string { return nb.Title }, func(nb NavButton) {
					a.navPillButton(nb)
				})
			})
		})
	})
	ui.For(func() []Shelf { return explore.Get().Shelves }, func(sh Shelf) string { return sh.UID }, func(sh Shelf) {
		a.shelfView(sh)
	})
}

// moodsPage lists every Moods & genres button grouped in calm sections.
func (a *app) moodsPage() {
	groups := ui.NewAsync(func() int { return a.authGen.Get() }, func(ctx context.Context, _ int) ([]NavGroup, error) {
		return a.fetchMoodsGenres(ctx)
	})
	ui.Column().Style(pageRoot).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
				ui.Loading(func() { a.loadingView("Memuat moods & genres…") }, func() {
					a.scrollArea("moods", func() {
						ui.Column().Style(s.Padding(12, 28, 112, 28), s.Gap(26)).Children(func() {
							ui.Column().Style(s.Gap(4)).Children(func() {
								ui.Text("Moods & genres").Style(pageTitle)
								ui.Text("Pilih nuansa musik sesuai suasana hatimu.").Style(mutedOnCard)
							})
							ui.For(func() []NavGroup { return groups.Get() }, func(g NavGroup) string { return g.Title },
								func(g NavGroup) {
									ui.Column().Style(s.Gap(12), s.Padding(18), s.Radius(20), s.Background(colCard),
										s.BorderWidth(1), s.BorderColor(colEdge)).Children(func() {
										if g.Title != "" {
											ui.Text(g.Title).Style(sectionTitle)
										}
										ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
											for _, nb := range g.Buttons {
												nb := nb
												a.navPillButton(nb)
											}
										})
									})
								})
						})
					}).Style(s.Grow(1), s.Width(s.Fill))
				})
			})
		})
	})
}

// libraryTabs are the collections the Library page offers.
var libraryTabs = []struct{ label, kind string }{
	{"Playlists", "playlists"},
	{"Lagu", "songs"},
	{"Album", "albums"},
	{"Artis", "artists"},
	{"Podcast", "podcasts"},
}

// libraryPage shows the signed-in account's library, one collection per tab.
func (a *app) libraryPage() {
	rows := ui.NewAsync(func() string {
		return fmt.Sprintf("%v|%d|%d", a.loggedIn.Get(), a.libraryTab.Get(), a.authGen.Get())
	}, func(ctx context.Context, key string) ([]RowItem, error) {
		ok, rest, _ := strings.Cut(key, "|")
		tab, _, _ := strings.Cut(rest, "|")
		if ok != "true" {
			return nil, nil
		}
		var idx int
		fmt.Sscanf(tab, "%d", &idx)
		if idx < 0 || idx >= len(libraryTabs) {
			idx = 0
		}
		return a.fetchLibrary(ctx, libraryTabs[idx].kind)
	})
	ui.Column().Style(pageRoot).Children(func() {
		ui.Column().Style(s.Padding(12, 28, 12, 28), s.Gap(12)).Children(func() {
			ui.Text("Library").Style(pageTitle)
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				for i, tab := range libraryTabs {
					idx := i
					ui.Button(tab.label).OnClick(func() { a.libraryTab.Set(idx) }).Style(navPill,
						s.When(func() bool { return a.libraryTab.Get() == idx }, navPillActive))
				}
			})
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return !a.loggedIn.Get() }, func() {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(36), s.Align(s.Center),
					s.Justify(s.Center), s.Gap(12)).Children(func() {
					ui.Box().Style(s.Width(56), s.Height(56), s.Radius(18), s.Background(colSoft),
						s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(iconLibrary).Style(s.Width(24), s.Height(24), s.TextColor(colInkMute))
					})
					ui.Text("Masuk dengan akun Google untuk melihat playlist, lagu, album, dan artis di library-mu.").
						Style(s.FontSize(13), s.TextColor(colInkMute), s.MaxWidth(420), s.TextAlign(s.Center))
					ui.Button("Masuk").OnClick(func() { a.navigate(route{Page: "settings"}) }).Style(darkBtn)
				})
			}, func() {
				ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
					ui.Loading(func() { a.loadingView("Memuat library…") }, func() {
						ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
							a.emptyView("Belum ada apa-apa di koleksi ini.")
						}, func() {
							a.scrollArea("library", func() {
								ui.Column().Style(s.Padding(0, 22, 112, 22), s.Gap(4)).Children(func() {
									ui.For(func() []RowItem { return rows.Get() }, func(r RowItem) string { return r.UID },
										func(r RowItem) {
											a.resultRow(r)
										})
								})
							}).Style(s.Grow(1), s.Width(s.Fill))
						})
					})
				})
			})
		})
	})
}

// ---- Stats ----

// artistCount is how often an artist's songs were played.
type artistCount struct {
	Artists string
	Count   int
}

// topPlayStats returns the most played songs, most played first.
func (a *app) topPlayStats(n int) []PlayStat {
	list := append([]PlayStat(nil), a.stats.Get()...)
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].Title < list[j].Title
	})
	if len(list) > n {
		list = list[:n]
	}
	return list
}

// topArtistStats groups plays by artist name, most played first.
func (a *app) topArtistStats(n int) []artistCount {
	by := map[string]int{}
	for _, st := range a.stats.Get() {
		for _, name := range strings.Split(st.Artists, ",") {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			by[name] += st.Count
		}
	}
	var out []artistCount
	for name, count := range by {
		out = append(out, artistCount{Artists: name, Count: count})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Artists < out[j].Artists
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// statsSummary totals plays, songs, artists and listening time.
func (a *app) statsSummary() (plays, songs, artists int, seconds int) {
	names := map[string]bool{}
	for _, st := range a.stats.Get() {
		plays += st.Count
		songs++
		seconds += st.Count * st.Seconds
		for _, name := range strings.Split(st.Artists, ",") {
			if name = strings.TrimSpace(name); name != "" {
				names[name] = true
			}
		}
	}
	return plays, songs, len(names), seconds
}

func (a *app) statsPage() {
	ui.Column().Style(pageRoot).Children(func() {
		a.scrollArea("stats", func() {
			ui.Column().Style(s.Padding(12, 28, 112, 28), s.Gap(24), s.MaxWidth(780)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text("Statistik").Style(pageTitle)
					ui.Text("Ringkasan kebiasaan mendengarkanmu.").Style(mutedOnCard)
				})
				ui.Show(func() bool { return len(a.stats.Get()) == 0 }, func() {
					a.emptyView("Belum ada riwayat putar. Putar lagu dulu untuk melihat statistikmu.")
				}, func() {
					ui.Row().Style(s.Gap(12), s.Wrap(true)).Children(func() {
						a.statCard("Total putar", func() string {
							plays, _, _, _ := a.statsSummary()
							return fmt.Sprintf("%d", plays)
						})
						a.statCard("Lagu berbeda", func() string {
							_, songs, _, _ := a.statsSummary()
							return fmt.Sprintf("%d", songs)
						})
						a.statCard("Artis berbeda", func() string {
							_, _, artists, _ := a.statsSummary()
							return fmt.Sprintf("%d", artists)
						})
						a.statCard("Perkiraan waktu", func() string {
							_, _, _, seconds := a.statsSummary()
							return fmtDuration(float64(seconds))
						})
					})
					ui.Column().Style(s.Gap(8), s.Padding(16), s.Radius(20), s.Background(colCard),
						s.BorderWidth(1), s.BorderColor(colEdge)).Children(func() {
						ui.Text("Lagu paling sering diputar").Style(sectionTitle, s.PaddingX(6), s.PaddingBottom(4))
						ui.For(func() []PlayStat { return a.topPlayStats(8) }, func(st PlayStat) string { return st.VideoID },
							func(st PlayStat) {
								ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10, 8, 10), s.Gap(12), s.Align(s.Center),
									s.Radius(12), s.Hover(s.Background(colHoverRow))).Children(func() {
									a.cover(songThumb(st.VideoID), 42, 42, 10)
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
										ui.Text(st.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colInk), s.SingleLine(true))
										ui.Text(st.Artists).Style(s.FontSize(11), s.TextColor(colInkMute), s.SingleLine(true))
									})
									ui.Text(fmt.Sprintf("%d×", st.Count)).Style(s.FontSize(12), s.FontWeight(s.Semibold),
										s.TextColor(colInkSub), s.PaddingX(10), s.PaddingY(4), s.Radius(10), s.Background(colSoft))
								})
							})
					})
					ui.Column().Style(s.Gap(8), s.Padding(16), s.Radius(20), s.Background(colCard),
						s.BorderWidth(1), s.BorderColor(colEdge)).Children(func() {
						ui.Text("Artis paling sering diputar").Style(sectionTitle, s.PaddingX(6), s.PaddingBottom(4))
						ui.For(func() []artistCount { return a.topArtistStats(8) }, func(ac artistCount) string { return ac.Artists },
							func(ac artistCount) {
								ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(12), s.Align(s.Center),
									s.Radius(12), s.Hover(s.Background(colHoverRow))).Children(func() {
									ui.Text(ac.Artists).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colInk), s.Grow(1), s.SingleLine(true))
									ui.Text(fmt.Sprintf("%d×", ac.Count)).Style(s.FontSize(12), s.FontWeight(s.Semibold),
										s.TextColor(colInkSub), s.PaddingX(10), s.PaddingY(4), s.Radius(10), s.Background(colSoft))
								})
							})
					})
				})
			})
		}).Style(s.Grow(1), s.Width(s.Fill))
	})
}

func (a *app) statCard(label string, value func() string) {
	ui.Column().Style(s.Grow(1), s.Padding(18), s.Radius(18), s.Background(colCard),
		s.BorderWidth(1), s.BorderColor(colEdge),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(23, 20, 17, 0.04)}),
		s.Gap(4), s.MinWidth(150)).Children(func() {
		ui.Text(value).Style(s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(colInk))
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colInkMute))
	})
}

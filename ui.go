package main

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"

	_ "golang.org/x/image/webp"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A warm paper design: a white content column with a soft "Now Playing"
// panel on the right and a dark floating player pill with a waveform over
// the content.

var (
	colCard      = s.Hex("#fefefd")
	colInk       = s.Hex("#1b1815")
	colInkMute   = s.Hex("#8b837a")
	colPanel     = s.Hex("#eeeeee")
	colPanelRow  = s.Hex("#f6f5f4")
	colPanelHov  = s.Hex("#e4e2e0")
	colAccent    = s.Hex("#ecd24a")
	colAccentInk = s.Hex("#231d08")
	colBar       = s.Hex("#57514f")
	colBarText   = s.Hex("#f3efea")
	colBarMute   = s.Hex("#bdb4ae")
	colBarHover  = s.Hex("#6b6563")
	colBarIdle   = s.Hex("#7c7572")
	colHoverRow  = s.Hex("#f2efea")
	colDanger    = s.Hex("#b3402c")
	heroFrom     = s.Hex("#8a3d10")
	heroTo       = s.Hex("#b96c35")
	heroInk      = s.Hex("#fff8f1")
	heroSoft     = s.Hex("#f0d9c6")
	heroKick     = s.Hex("#f3d5bd")
)

var (
	bodyText    = s.Of(s.FontSize(13), s.TextColor(colInk))
	mutedOnCard = s.Of(s.FontSize(12), s.TextColor(colInkMute))
	pageRoot    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))

	topTextBtn = s.Of(s.PaddingX(10), s.PaddingY(6), s.Radius(8), s.Background(s.Transparent),
		s.BorderWidth(0), s.TextColor(colInkMute), s.FontSize(12), s.Hover(s.Background(colHoverRow)))
	topTextActive = s.Of(s.TextColor(colInk), s.FontWeight(s.Semibold))
	topIconBtn    = s.Of(s.Width(32), s.Height(32), s.Padding(0), s.Radius(16), s.Background(s.Transparent),
		s.BorderWidth(0), s.TextColor(colInkMute), s.FontSize(13), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(colHoverRow)))
	seeAllBtn = s.Of(s.PaddingX(8), s.PaddingY(4), s.Radius(8), s.Background(s.Transparent),
		s.BorderWidth(0), s.TextColor(colInkMute), s.FontSize(11), s.Hover(s.Background(colHoverRow)))
	rowIconBtn = s.Of(s.Width(30), s.Height(30), s.Padding(0), s.Radius(15), s.Background(s.Transparent),
		s.BorderWidth(0), s.TextColor(colInkMute), s.FontSize(13), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(colHoverRow)))
	smallIconBtn = s.Of(s.Width(26), s.Height(26), s.Padding(0), s.Radius(13), s.Background(s.Transparent),
		s.BorderWidth(0), s.TextColor(colInkMute), s.FontSize(11), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(colHoverRow)))

	darkBtn = s.Of(s.PaddingX(16), s.PaddingY(8), s.Radius(10), s.Background(colInk),
		s.TextColor(s.Hex("#fffdf9")), s.BorderWidth(0), s.FontSize(12), s.FontWeight(s.Semibold),
		s.Gap(6), s.Align(s.Center), s.Hover(s.Background(s.Hex("#39332d"))))
	plainBtn = s.Of(s.PaddingX(12), s.PaddingY(7), s.Radius(9), s.Background(s.Transparent),
		s.BorderWidth(1), s.BorderColor(s.Hex("#d8d2ca")), s.TextColor(colInk), s.FontSize(12),
		s.Gap(6), s.Align(s.Center), s.Hover(s.Background(colHoverRow)))
	sectionTitle = s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colInk))

	barIconBtn = s.Of(s.Width(30), s.Height(30), s.Padding(0), s.Radius(15), s.Background(s.Transparent),
		s.BorderWidth(0), s.TextColor(colBarText), s.FontSize(13), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(colBarHover)))
	barPlayBtn = s.Of(s.Width(34), s.Height(34), s.Padding(0), s.Radius(17), s.Background(colAccent),
		s.TextColor(colAccentInk), s.BorderWidth(0), s.FontSize(13), s.FontWeight(s.Bold),
		s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(s.Hex("#f5df6a"))))
)

// appScrollbar keeps the scroll bars visible at rest so long pages read as
// scrollable, in the same warm ink as the rest of the interface.
var appScrollbar = ui.ScrollbarStyle{
	TrackWidth: 12,
	ThumbWidth: 6,
	Track:      s.RGBA(27, 24, 21, 0.04),
	Thumb:      s.RGBA(27, 24, 21, 0.24),
	Hover:      s.RGBA(27, 24, 21, 0.40),
	Active:     s.RGBA(27, 24, 21, 0.55),
}

// scrollArea is a ScrollView whose bar fades in while the page scrolls or
// the pointer is over it, keeping the pages clean at rest.
func scrollArea() ui.Element {
	return ui.ScrollView().ScrollbarStyle(appScrollbar)
}

// view makes the window's interface. It runs once, as the window opens.
func (a *app) view() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colCard)).Children(func() {
		a.topBar()
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Gap(4), s.Align(s.Stretch)).Children(func() {
			a.pages()
			a.nowPlayingPanel()
		})
		// The player pill floats over the content.
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(14), s.Justify(s.Center),
			s.PaddingX(24), s.ZIndex(2)).Children(func() {
			a.playerBar()
		})
		// The lyrics splash covers everything, drawn from the cover colour.
		ui.Show(func() bool { return a.lyricsMode.Get() }, func() {
			a.lyricsSplash()
		})
	})
}

// ---- Top bar ----

func (a *app) topBar() {
	ui.Row().Style(s.Width(s.Fill), s.Padding(14, 26, 10, 84), s.Gap(4), s.Align(s.Center),
		s.Background(colCard), s.ZIndex(1)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Height(28), s.Align(s.Center), s.MinWidth(0)).DragWindow().Children(func() {
			ui.Text(func() string { return a.breadcrumb() }).Style(s.FontSize(12), s.TextColor(colInkMute), s.SingleLine(true))
		})
		ui.Button("").OnClick(func() { a.navigate(route{Page: "search"}) }).Style(topIconBtn).Label("Buka pencarian").
			Tooltip("Cari").Children(func() {
			ui.Icon(iconSearch).Style(s.Width(17), s.Height(17))
		})
		ui.Button("New Releases").OnClick(func() {
			a.homeTab.Set(1)
			if a.route.Peek().Page != "home" {
				a.navigate(route{Page: "home"})
			}
		}).Style(topTextBtn, s.When(func() bool { return a.route.Get().Page == "home" && a.homeTab.Get() == 1 }, topTextActive))
		ui.Button("New Feed").OnClick(func() {
			a.homeTab.Set(0)
			if a.route.Peek().Page != "home" {
				a.navigate(route{Page: "home"})
			}
		}).Style(topTextBtn, s.When(func() bool { return a.route.Get().Page == "home" && a.homeTab.Get() == 0 }, topTextActive))
		ui.Button("Shuffle Play").OnClick(a.shufflePlay).Style(topTextBtn)
		ui.Row().Style(s.Width(6))
		ui.Button("").OnClick(func() { a.navigate(route{Page: "explore"}) }).Style(topIconBtn, s.When(func() bool { return a.route.Get().Page == "explore" },
			s.Background(colPanel))).Label("Explore").Tooltip("Explore").Children(func() {
			ui.Icon(iconCompass).Style(s.Width(17), s.Height(17))
		})
		ui.Button("").OnClick(func() { a.navigate(route{Page: "library"}) }).Style(topIconBtn, s.When(func() bool { return a.route.Get().Page == "library" },
			s.Background(colPanel))).Label("Library").Tooltip("Library").Children(func() {
			ui.Icon(iconLibrary).Style(s.Width(17), s.Height(17))
		})
		ui.Button("").OnClick(func() { a.navigate(route{Page: "settings"}) }).Style(topIconBtn).Label("Buka pengaturan").
			Tooltip("Pengaturan").Children(func() {
			ui.Icon(iconSettings).Style(s.Width(17), s.Height(17))
		})
		ui.Button("").OnClick(func() { a.navigate(route{Page: "favorites"}) }).Style(topIconBtn, s.When(func() bool { return a.route.Get().Page == "favorites" },
			s.Background(colPanel))).Label("Lagu disukai").
			Tooltip("Lagu disukai").Children(func() {
			ui.Icon(iconHeart).Style(s.Width(17), s.Height(17))
		})
		a.headerAvatar()
	})
}

// headerAvatar shows the signed-in account's Google profile picture, or
// the initial of its name when there is none.
func (a *app) headerAvatar() {
	ui.Row().Style(s.Width(28), s.Height(28), s.Radius(14), s.Background(colPanel), s.Align(s.Center),
		s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Overflow(s.Clip)).
		OnClick(func() { a.navigate(route{Page: "settings"}) }).Children(func() {
		ui.Show(func() bool { return a.accountAvatar.Get() != "" }, func() {
			a.coverOf(func() string { return a.accountAvatar.Get() }, 28, 28, 14)
		}, func() {
			ui.Text(func() string { return initialOf(a.accountName.Get()) }).
				Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colInk))
		})
	})
}

func (a *app) breadcrumb() string {
	r := a.route.Get()
	switch r.Page {
	case "home":
		if a.homeTab.Get() == 1 {
			return "Browse  ›  New Releases"
		}
		return "Browse  ›  New Feed"
	case "search":
		return "Browse  ›  Cari"
	case "favorites":
		return "My music  ›  Favorite Songs"
	case "recent":
		return "My music  ›  Recently Played"
	case "settings":
		return "My Account"
	case "explore":
		return "Jelajahi  ›  Explore"
	case "moods":
		return "Jelajahi  ›  Moods & genres"
	case "library":
		return "Koleksi  ›  Library"
	case "stats":
		return "Koleksi  ›  Statistik"
	case "browse":
		switch r.ID {
		case "FEmusic_charts":
			return "Jelajahi  ›  Charts"
		case "FEmusic_new_releases":
			return "Jelajahi  ›  New Releases"
		case "FEmusic_moods_and_genres", "FEmusic_moods_and_genres_category":
			return "Jelajahi  ›  Moods & genres"
		}
		return "Library  ›  " + kindLabel(a.browseKind(r.ID))
	}
	return "Musictune"
}

func (a *app) browseKind(id string) string {
	switch {
	case strings.HasPrefix(id, "MPREb"):
		return "Album"
	case strings.HasPrefix(id, "VL"):
		return "Playlist"
	case strings.HasPrefix(id, "UC"):
		return "Artists"
	case id == "VLLM":
		return "Liked on YouTube"
	}
	return "Halaman"
}

func initialOf(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	r := []rune(name)
	return strings.ToUpper(string(r[0]))
}

// ---- Pages ----

func (a *app) pages() {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(func() route { return a.route.Get() }, func(r route) {
			switch r.Page {
			case "home":
				a.homePage()
			case "search":
				a.searchPage()
			case "browse":
				a.browsePage(r)
			case "explore":
				a.explorePage()
			case "moods":
				a.moodsPage()
			case "library":
				a.libraryPage()
			case "stats":
				a.statsPage()
			case "favorites":
				a.favoritesPage()
			case "recent":
				a.recentPage()
			case "settings":
				a.settingsPage()
			default:
				a.homePage()
			}
		})
	})
}

func (a *app) homePage() {
	home := ui.NewAsync(func() string { return a.homeHomeKey() }, func(ctx context.Context, key string) (HomePage, error) {
		_, params, _ := strings.Cut(key, "|")
		return a.fetchHome(ctx, params)
	})
	ui.Column().Style(pageRoot).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
				ui.Loading(func() { a.loadingView("Memuat beranda…") }, func() {
					scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Padding(12, 28, 112, 28), s.Gap(26)).Children(func() {
							ui.Show(func() bool { return a.sessionExpired.Get() }, func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Padding(14, 16, 14, 16), s.Radius(14),
									s.Background(colPanel)).Children(func() {
									ui.Text("Sesi login YouTube Music sudah berakhir, jadi beranda masih menampilkan konten umum. Login ulang untuk memuat beranda akunmu.").
										Style(s.FontSize(12), s.TextColor(colInk), s.Grow(1), s.MaxLines(2))
									ui.Button("Login ulang").OnClick(func() { a.navigate(route{Page: "settings"}) }).Style(darkBtn)
								})
							})
							a.homeChipsRow(home)
							a.heroBanner(home)
							a.homeSpeedDial()
							ui.For(func() []Shelf { return visibleShelves(home.Get().Shelves, a.homeTab.Get()) },
								func(sh Shelf) string { return sh.UID }, func(sh Shelf) {
									a.shelfView(sh)
								})
							a.recentSection()
						})
					})
				})
			})
		})
	})
}

// homeHomeKey keys the home feed's async load on the signed-in state and
// the selected category chip.
func (a *app) homeHomeKey() string {
	in := "out"
	if a.loggedIn.Get() {
		in = "in"
	}
	return in + "|" + a.homeChip.Get().Params
}

func visibleShelves(shelves []Shelf, tab int) []Shelf {
	if tab != 1 {
		return shelves
	}
	var out []Shelf
	for _, sh := range shelves {
		if strings.Contains(strings.ToLower(sh.Title), "new") {
			out = append(out, sh)
		}
	}
	if len(out) == 0 {
		return shelves
	}
	return out
}

// heroPick chooses the banner's item: the first album, playlist or artist
// with artwork.
func heroPick(page HomePage) (RowItem, string, bool) {
	for _, sh := range page.Shelves {
		for _, it := range sh.Items {
			if it.Kind != "song" && it.Thumbnail != "" && it.BrowseID != "" {
				return it, sh.Title, true
			}
		}
	}
	return RowItem{}, "", false
}

func heroKicker(kind string) string {
	switch kind {
	case "album":
		return "ALBUM"
	case "playlist":
		return "CURATED PLAYLIST"
	case "artist":
		return "ARTIST"
	}
	return "FEATURED"
}

func (a *app) heroBanner(home *ui.Async[HomePage]) {
	ui.Show(func() bool {
		_, _, ok := heroPick(home.Get())
		return ok
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(200), s.Radius(18), s.Overflow(s.Clip),
			s.Padding(28, 28, 24, 28), s.Gap(18), s.Align(s.Center),
			s.Background(heroFrom),
			ui.GradientFill(ui.LinearGradient{From: heroFrom, To: heroTo, Angle: 100}),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
				ui.Text(func() string {
					it, _, _ := heroPick(home.Get())
					return heroKicker(it.Kind)
				}).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(heroKick), s.LetterSpacing(1.2))
				ui.Text(func() string {
					it, _, _ := heroPick(home.Get())
					return it.Title
				}).Style(s.FontSize(27), s.FontWeight(s.Bold), s.TextColor(heroInk), s.SingleLine(true))
				ui.Text(func() string {
					it, sh, _ := heroPick(home.Get())
					if it.Subtitle != "" {
						return it.Subtitle
					}
					return sh
				}).Style(s.FontSize(13), s.TextColor(heroSoft), s.MaxLines(2))
				ui.Row().Style(s.Gap(8), s.PaddingTop(10)).Children(func() {
					ui.Button("").OnClick(func() {
						if it, _, ok := heroPick(home.Peek()); ok {
							a.openRow(it)
						}
					}).Style(s.Of(s.PaddingX(16), s.PaddingY(8), s.Radius(18), s.Background(s.Hex("#fff8ef")),
						s.TextColor(s.Hex("#3c2413")), s.BorderWidth(0), s.FontSize(13), s.FontWeight(s.Semibold),
						s.Gap(7), s.Align(s.Center), s.Hover(s.Background(s.Hex("#fffdf8"))))).
						Label("Putar").Children(func() {
						ui.Icon(iconPlay).Style(s.Width(12), s.Height(12))
						ui.Text("Putar").Style(s.NoWrap(true))
					})
				})
			})
			a.coverOf(func() string {
				it, _, ok := heroPick(home.Get())
				if !ok {
					return ""
				}
				return it.Thumbnail
			}, 164, 164, 16)
		})
	})
}

func (a *app) shelfView(sh Shelf) {
	ui.Column().Style(s.Gap(16)).Children(func() {
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			ui.Text(sh.Title).Style(sectionTitle, s.Grow(1), s.SingleLine(true))
			ui.Button("See all").OnClick(func() { a.openShelfAll(sh) }).Style(seeAllBtn)
		})
		ui.Row().Style(s.Overflow(s.ScrollX), s.Gap(16), s.PaddingBottom(8), s.Align(s.Start)).
			ScrollbarStyle(appScrollbar).Children(func() {
			for _, it := range sh.Items {
				a.card(it)
			}
		})
	})
}

// openShelfAll opens the first album or playlist of a shelf, or plays the
// shelf's songs.
func (a *app) openShelfAll(sh Shelf) {
	for _, it := range sh.Items {
		if it.BrowseID != "" {
			a.navigate(route{Page: "browse", ID: it.BrowseID, Params: it.BrowseParams})
			return
		}
	}
	for _, it := range sh.Items {
		if it.Kind == "song" && it.ContextID != "" {
			a.playFromContext(it.ContextID, it.Index)
			return
		}
	}
}

func (a *app) card(it RowItem) {
	circle := it.Kind == "artist"
	align := s.Start
	if circle {
		align = s.Center
	}
	ui.Column().Style(s.Width(132), s.Gap(10), s.Align(align), s.Cursor(s.CursorPointer)).OnClick(func() {
		a.openRow(it)
	}).Children(func() {
		if circle {
			a.cover(it.Thumbnail, 120, 120, 60)
		} else {
			a.cover(it.Thumbnail, 132, 132, 14)
		}
		ui.Column().Style(s.Gap(3), s.Align(align), s.Width(s.Fill)).Children(func() {
			ui.Text(it.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colInk),
				s.SingleLine(true), s.When(circle, s.TextAlign(s.Center)))
			ui.Text(it.Subtitle).Style(s.FontSize(11), s.TextColor(colInkMute),
				s.SingleLine(true), s.When(circle, s.TextAlign(s.Center)))
		})
	})
}

func firstN[T any](list []T, n int) []T {
	if len(list) <= n {
		return list
	}
	return list[:n]
}

func (a *app) recentSection() {
	ui.Show(func() bool { return len(a.recent.Get()) > 0 }, func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				ui.Text("Recently played").Style(sectionTitle, s.Grow(1))
				ui.Button("See all").OnClick(func() { a.navigate(route{Page: "recent"}) }).Style(seeAllBtn)
			})
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.For(func() []Song { return firstN(a.recent.Get(), 5) },
					func(sc Song) string { return sc.UID }, func(sc Song) { a.songRow(sc) })
			})
		})
	})
}

func (a *app) searchPage() {
	results := ui.NewAsync(func() string { return a.searchQuery.Get() }, func(ctx context.Context, q string) ([]RowItem, error) {
		if q == "" {
			return nil, nil
		}
		return a.fetchSearch(ctx, q)
	})
	ui.Column().Style(pageRoot).Children(func() {
		ui.Row().Style(s.Padding(10, 28, 14, 28), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.searchDraft).Placeholder("Cari lagu, album, artis…").Search().OnSubmit(a.submitSearch).
				Style(s.Grow(1), s.MaxWidth(560))
			ui.Button("Cari sekarang").OnClick(a.submitSearch).Style(darkBtn)
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return a.searchQuery.Get() != "" }, func() {
				ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
					ui.Loading(func() { a.loadingView("Mencari…") }, func() {
						ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
							a.searchFilterRow(results)
							scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
								ui.Column().Style(s.Padding(0, 20, 112, 20), s.Gap(4)).Children(func() {
									ui.For(func() []RowItem {
										return filterRows(results.Get(), a.searchFilter.Get())
									}, func(r RowItem) string { return r.UID }, func(r RowItem) {
										a.resultRow(r)
									})
								})
							})
						})
					})
				})
			}, func() {
				a.searchDiscovery()
			})
		})
	})
}

// searchFilterRow lets the search results be narrowed to one kind.
func (a *app) searchFilterRow(results *ui.Async[[]RowItem]) {
	filters := []struct{ key, label string }{
		{"", "Semua"}, {"song", "Lagu"}, {"album", "Album"}, {"playlist", "Playlist"}, {"artist", "Artis"},
	}
	ui.Row().Style(s.Padding(4, 28, 10, 28), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.Show(func() bool { return len(results.Get()) > 0 }, func() {
			for _, f := range filters {
				f := f
				ui.Button(f.label).OnClick(func() { a.searchFilter.Set(f.key) }).Style(navPill,
					s.When(func() bool { return a.searchFilter.Get() == f.key }, navPillActive))
			}
		})
	})
}

func filterRows(rows []RowItem, filter string) []RowItem {
	if filter == "" {
		return rows
	}
	var out []RowItem
	for _, r := range rows {
		if r.Kind == filter {
			out = append(out, r)
		}
	}
	return out
}

// searchDiscovery is what the search page shows before a query: the
// Explore discovery feed, plus suggestions taken from the songs the user
// already likes and plays.
func (a *app) searchDiscovery() {
	explore := ui.NewAsync(func() bool { return a.loggedIn.Get() }, func(ctx context.Context, _ bool) (ExplorePage, error) {
		return a.fetchExplore(ctx)
	})
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Padding(10, 28, 10, 28), s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Segmented(a.searchDiscTab, "Explore", "Saran").FillEqually().Style(s.Width(240))
			ui.Text("Ketik judul lagu, album, atau artis, lalu tekan Enter.").Style(s.FontSize(12), s.TextColor(colInkMute))
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return a.searchDiscTab.Get() == 0 }, func() {
				ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
					ui.Loading(func() { a.loadingView("Memuat explore…") }, func() {
						scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Padding(12, 28, 112, 28), s.Gap(26)).Children(func() {
								a.exploreDiscovery(explore)
							})
						})
					})
				})
			}, func() {
				suggestions := func() []Song { return a.searchSuggestions() }
				ui.Show(func() bool { return len(suggestions()) == 0 }, func() {
					a.emptyView("Belum ada saran. Suka atau putar beberapa lagu dulu.")
				}, func() {
					scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Padding(6, 20, 112, 20), s.Gap(4)).Children(func() {
							ui.Text("Mungkin kamu suka").Style(sectionTitle, s.Padding(10, 20, 6, 20))
							ui.For(suggestions, func(sc Song) string { return sc.UID }, func(sc Song) {
								a.songRow(sc)
							})
						})
					})
				})
			})
		})
	})
}

// searchSuggestions lists songs to try: favorites first, then recent plays.
func (a *app) searchSuggestions() []Song {
	seen := map[string]bool{}
	var out []Song
	add := func(list []Song) {
		for _, sc := range list {
			if sc.VideoID == "" || seen[sc.VideoID] || len(out) >= 10 {
				continue
			}
			seen[sc.VideoID] = true
			sc.UID = sc.VideoID
			sc.ContextID = ""
			out = append(out, sc)
		}
	}
	add(a.favorites.Peek())
	add(a.recent.Peek())
	return out
}

func (a *app) resultRow(r RowItem) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 10, 10, 10), s.Gap(12), s.Align(s.Center), s.Radius(12),
		s.Hover(s.Background(colHoverRow))).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(14), s.Align(s.Center), s.Cursor(s.CursorPointer)).
			OnClick(func() { a.openRow(r) }).Children(func() {
			a.cover(r.Thumbnail, 46, 46, 10)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(r.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colInk), s.SingleLine(true))
				sub := r.Subtitle
				if r.Kind != "song" {
					sub = kindLabel(r.Kind) + " • " + sub
				}
				ui.Text(sub).Style(s.FontSize(11), s.TextColor(colInkMute), s.SingleLine(true))
			})
		})
		if r.Duration > 0 {
			ui.Text(fmtDuration(float64(r.Duration))).Style(s.FontSize(11), s.TextColor(colInkMute), s.Width(42), s.TextAlign(s.End))
		}
		if r.Kind == "song" {
			song := rowToSong(r)
			a.favButton(song)
			ui.Button("").OnClick(func() { a.enqueue(song) }).Style(rowIconBtn).Label("Tambah ke antrean").
				Tooltip("Tambah ke antrean").Children(func() {
				ui.Icon(iconPlus).Style(s.Width(15), s.Height(15))
			})
		}
	})
}

func kindLabel(kind string) string {
	switch kind {
	case "album":
		return "Album"
	case "playlist":
		return "Playlist"
	case "artist":
		return "Artis"
	case "song":
		return "Lagu"
	default:
		return "Halaman"
	}
}

func (a *app) browsePage(r route) {
	page := ui.NewAsync(func() string { return r.ID + "\x00" + r.Params }, func(ctx context.Context, _ string) (BrowsePage, error) {
		return a.fetchBrowse(ctx, r.ID, r.Params)
	})
	ui.Column().Style(pageRoot).Children(func() {
		ui.Row().Style(s.Padding(12, 28, 10, 28), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Button("").OnClick(a.goBack).Style(plainBtn).Label("Kembali").Children(func() {
				ui.Icon(iconBack).Style(s.Width(14), s.Height(14))
				ui.Text("Kembali").Style(s.NoWrap(true))
			})
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
				ui.Loading(func() { a.loadingView("Memuat…") }, func() {
					scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Padding(12, 28, 112, 28), s.Gap(24)).Children(func() {
							ui.Row().Style(s.Gap(18), s.Align(s.Center)).Children(func() {
								ui.Show(func() bool { return page.Get().Thumbnail != "" }, func() {
									a.coverOf(func() string { return page.Get().Thumbnail }, 146, 146, 14)
								})
								ui.Column().Style(s.Gap(6), s.Grow(1), s.MinWidth(0)).Children(func() {
									ui.Text(func() string { return page.Get().Title }).
										Style(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(colInk), s.SingleLine(true))
									ui.Text(func() string { return page.Get().Subtitle }).
										Style(s.FontSize(12), s.TextColor(colInkMute))
									ui.Show(func() bool { return len(page.Get().Songs) > 0 }, func() {
										ui.Row().Style(s.Gap(8), s.PaddingTop(6)).Children(func() {
											a.playAllButton(func() {
												if p := page.Get(); len(p.Songs) > 0 {
													a.playFromContext(p.Songs[0].ContextID, 0)
												}
											})
										})
									})
								})
							})
							ui.Show(func() bool { return len(page.Get().Songs) > 0 }, func() {
								ui.Column().Style(s.Gap(2)).Children(func() {
									ui.For(func() []Song { return page.Get().Songs }, func(sc Song) string { return sc.UID }, func(sc Song) {
										a.songRow(sc)
									})
								})
							})
							ui.For(func() []Shelf { return page.Get().Shelves }, func(sh Shelf) string { return sh.UID }, func(sh Shelf) {
								ui.Column().Style(s.Gap(8)).Children(func() {
									if sh.Title != "" {
										ui.Text(sh.Title).Style(sectionTitle)
									}
									ui.Row().Style(s.Overflow(s.ScrollX), s.Gap(16), s.PaddingBottom(8), s.Align(s.Start)).
										ScrollbarStyle(appScrollbar).Children(func() {
										for _, it := range sh.Items {
											a.card(it)
										}
									})
								})
							})
						})
					})
				})
			})
		})
	})
}

func (a *app) favoritesPage() {
	ui.Column().Style(pageRoot).Children(func() {
		ui.Show(func() bool { return len(a.favorites.Get()) > 0 }, func() {
			ui.Row().Style(s.Padding(10, 28, 14, 28), s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%d lagu disukai", len(a.favorites.Get())) }).
					Style(sectionTitle, s.Grow(1))
				a.playAllButton(func() {
					if songs := a.favorites.Peek(); len(songs) > 0 {
						a.playList(songs, 0)
					}
				})
			})
			scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Padding(0, 20, 112, 20), s.Gap(4)).Children(func() {
					ui.For(a.favorites, func(sc Song) string { return sc.VideoID }, func(sc Song) {
						a.songRow(sc)
					})
				})
			})
		}, func() {
			a.emptyView("Belum ada lagu yang disukai. Tekan ikon hati di lagu mana pun.")
		})
	})
}

func (a *app) recentPage() {
	ui.Column().Style(pageRoot).Children(func() {
		ui.Show(func() bool { return len(a.recent.Get()) > 0 }, func() {
			ui.Row().Style(s.Padding(10, 28, 14, 28), s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%d lagu terakhir diputar", len(a.recent.Get())) }).
					Style(sectionTitle, s.Grow(1))
				a.playAllButton(func() {
					if songs := a.recent.Peek(); len(songs) > 0 {
						a.playList(songs, 0)
					}
				})
			})
			scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Padding(0, 20, 112, 20), s.Gap(4)).Children(func() {
					ui.For(a.recent, func(sc Song) string { return sc.VideoID }, func(sc Song) {
						a.songRow(sc)
					})
				})
			})
		}, func() {
			a.emptyView("Belum ada lagu yang baru diputar.")
		})
	})
}

func (a *app) settingsPage() {
	ui.Column().Style(pageRoot).Children(func() {
		scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Padding(12, 28, 112, 28), s.Gap(20), s.MaxWidth(680)).Children(func() {
				ui.Column().Style(s.Gap(10)).Children(func() {
					ui.Text("Akun YouTube Music").Style(sectionTitle)
					ui.Show(func() bool { return a.loggedIn.Get() }, func() {
						ui.Column().Style(s.Gap(8), s.Padding(14), s.Radius(14), s.Background(colPanel)).Children(func() {
							ui.Text(func() string { return a.accountName.Get() }).
								Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colInk))
							ui.Text(func() string { return a.accountEmail.Get() }).
								Style(s.FontSize(12), s.TextColor(colInkMute))
							ui.Show(func() bool { return a.sessionExpired.Get() }, func() {
								ui.Text("Sesi Google sudah berakhir atau cookie-nya tidak lagi berlaku. Login ulang supaya beranda, rekomendasi, dan halaman akunmu kembali muncul.").
									Style(s.FontSize(12), s.TextColor(colDanger), s.MaxWidth(560))
							})
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Show(func() bool { return a.sessionExpired.Get() }, func() {
									ui.Button("Login ulang").OnClick(a.logout).Style(darkBtn)
								})
								ui.Button("Keluar").OnClick(a.logout).Style(plainBtn)
							})
						})
					}, func() {
						ui.Column().Style(s.Gap(10)).Children(func() {
							ui.Text("Masuk dengan akun Google lewat Chrome/Edge/Brave (profil terpisah, jadi passkey dan 2FA jalan): login di browser sampai halaman YouTube Music terbuka, tutup window browser itu, lalu app otomatis mengambil sesinya.").
								Style(s.FontSize(13), s.TextColor(colInkMute), s.MaxWidth(560))
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Button("Masuk dengan Google (buka Chrome)").OnClick(a.startBrowserLogin).Style(darkBtn)
								ui.Button("Login lewat window app (cadangan)").OnClick(a.openGoogleLogin).Style(plainBtn)
								ui.Show(func() bool { return a.loginBusy.Get() }, func() {
									ui.Spinner()
									ui.Text("Menyambungkan akun…").Style(s.FontSize(12), s.TextColor(colInkMute))
								})
							})
							ui.Show(func() bool { return a.browserWaiting.Get() }, func() {
								ui.Column().Style(s.Gap(8), s.Padding(14), s.Radius(12), s.Background(colPanel), s.MaxWidth(540)).
									Children(func() {
										ui.Text(func() string { return "Login lewat " + a.browserName.Get() }).
											Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colInk))
										ui.Show(func() bool { return a.browserPhase.Get() == "signin" }, func() {
											ui.Text("Window browser terbuka untuk login Google (passkey dan 2FA didukung). Setelah sampai di halaman YouTube Music, TUTUP window browser tersebut supaya app bisa membaca sesinya.").
												Style(s.FontSize(12), s.TextColor(colInkMute), s.MaxWidth(520))
											ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
												ui.Spinner()
												ui.Text("Menunggu window browser ditutup…").Style(s.FontSize(12), s.TextColor(colInkMute))
												ui.Button("Batal").OnClick(a.cancelBrowserLogin).Style(plainBtn)
											})
										}, func() {
											ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
												ui.Spinner()
												ui.Text("Membaca sesi login dari browser…").Style(s.FontSize(12), s.TextColor(colInkMute))
												ui.Button("Batal").OnClick(a.cancelBrowserLogin).Style(plainBtn)
											})
										})
									})
							})
							ui.Show(func() bool { return a.loginErr.Get() != "" }, func() {
								ui.Text(func() string { return a.loginErr.Get() }).
									Style(s.FontSize(13), s.TextColor(colDanger), s.MaxWidth(560))
							})
							ui.Text("Tombol cadangan \"Login lewat window app\" memakai webview yang tidak bisa passkey: kalau Google meminta passkey, klik \"Try another way\" → \"Enter your password\". Untuk passkey, pakai tombol Chrome di atas.").
								Style(s.FontSize(11), s.TextColor(colInkMute), s.MaxWidth(560))
						})
						ui.Divider()
						ui.Column().Style(s.Gap(8)).Children(func() {
							ui.Text("Atau tempel cookie YouTube Music secara manual:").
								Style(s.FontSize(13), s.TextColor(colInkMute))
							ui.TextArea(a.cookieDraft).Placeholder("SAPISID=…; __Secure-3PSID=…; LOGIN_INFO=…").
								Style(s.MinHeight(80), s.Width(s.Fill))
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Button(func() string {
									if a.loginBusy.Get() {
										return "Memeriksa…"
									}
									return "Masuk dengan cookie"
								}).Disabled(func() bool { return a.loginBusy.Get() }).OnClick(a.login).Style(plainBtn)
							})
							ui.Text("Cara ambil: buka music.youtube.com lalu login, buka DevTools → Application → Cookies, salin cookie yang ada (SAPISID, __Secure-3PSID, LOGIN_INFO).").
								Style(s.FontSize(12), s.TextColor(colInkMute), s.MaxWidth(560))
						})
					})
				})
				ui.Divider()
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text("Tentang").Style(sectionTitle)
					ui.Text("Musictune Desktop — port desktop ArchiveTune (Android) dengan MyGo. Pemutar YouTube Music dengan beranda, pencarian, antrean, lirik, dan lagu disukai.").
						Style(s.FontSize(13), s.TextColor(colInkMute), s.MaxWidth(560))
				})
			})
		})
	})
}

// ---- Shared row / image components ----

func (a *app) songRow(sc Song) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 10, 10, 10), s.Gap(12), s.Align(s.Center), s.Radius(12),
		s.Hover(s.Background(colHoverRow))).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(14), s.Align(s.Center), s.Cursor(s.CursorPointer)).
			OnClick(func() { a.playRowSong(sc) }).Children(func() {
			a.cover(sc.Thumbnail, 44, 44, 10)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(sc.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colInk), s.SingleLine(true))
				ui.Text(sc.Artists).Style(s.FontSize(11), s.TextColor(colInkMute), s.SingleLine(true))
			})
		})
		if sc.Duration > 0 {
			ui.Text(fmtDuration(float64(sc.Duration))).Style(s.FontSize(11), s.TextColor(colInkMute), s.Width(42), s.TextAlign(s.End))
		}
		a.favButton(sc)
		ui.Button("").OnClick(func() { a.enqueue(sc) }).Style(rowIconBtn).Label("Tambah ke antrean").
			Tooltip("Tambah ke antrean").Children(func() {
			ui.Icon(iconPlus).Style(s.Width(15), s.Height(15))
		})
	})
}

// playRowSong plays a row's song with its list as the queue when it has
// one, or on its own.
func (a *app) playRowSong(sc Song) {
	if sc.ContextID != "" {
		a.playFromContext(sc.ContextID, sc.Index)
		return
	}
	a.playSong(sc)
}

// playAllButton is the dark "play all" button with a play icon.
func (a *app) playAllButton(onClick func()) ui.Element {
	return ui.Button("").OnClick(onClick).Style(darkBtn).Label("Putar semua").Children(func() {
		ui.Icon(iconPlay).Style(s.Width(11), s.Height(11))
		ui.Text("Putar semua").Style(s.NoWrap(true))
	})
}

func (a *app) favButton(sc Song) ui.Element {
	return ui.Button("").OnClick(func() { a.toggleFavorite(sc) }).Style(rowIconBtn).Label("Suka").
		Tooltip("Suka").Children(func() {
		ui.Show(func() bool { return a.isFavorite(sc.VideoID) }, func() {
			ui.Icon(iconHeartFilled).Style(s.Width(15), s.Height(15), s.TextColor(colInk))
		}, func() {
			ui.Icon(iconHeart).Style(s.Width(15), s.Height(15))
		})
	})
}

func (a *app) favButtonOf(song func() Song) ui.Element {
	return ui.Button("").OnClick(func() { a.toggleFavorite(song()) }).Style(rowIconBtn).Label("Suka").
		Tooltip("Suka").Children(func() {
		ui.Show(func() bool { return a.isFavorite(song().VideoID) }, func() {
			ui.Icon(iconHeartFilled).Style(s.Width(15), s.Height(15), s.TextColor(colInk))
		}, func() {
			ui.Icon(iconHeart).Style(s.Width(15), s.Height(15))
		})
	})
}

// coverOf shows the picture a function gives, fetching and decoding it off
// the main thread, with a placeholder while it loads or when there is none.
func (a *app) coverOf(url func() string, w, h, radius float32) ui.Element {
	el := ui.Box().Style(s.Width(w), s.Height(h), s.Radius(radius), s.Background(s.Hex("#e5e0d9")), s.Overflow(s.Clip))
	el.Children(func() {
		ui.Show(func() bool { return url() != "" }, func() {
			img := ui.NewAsync(url, a.fetchThumb)
			ui.Errored(func(err error, reset func()) {
				a.coverPlaceholder(w)
			}, func() {
				ui.Loading(func() {
					a.coverPlaceholder(w)
				}, func() {
					ui.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			})
		}, func() {
			a.coverPlaceholder(w)
		})
	})
	return el
}

func (a *app) cover(url string, w, h, radius float32) ui.Element {
	return a.coverOf(func() string { return url }, w, h, radius)
}

func (a *app) coverPlaceholder(size float32) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Icon(iconMusic).Style(s.Width(size/2.6), s.Height(size/2.6), s.TextColor(colInkMute))
	})
}

func (a *app) fetchThumb(ctx context.Context, url string) (ui.ImageSource, error) {
	if v, ok := a.bmpCache.Load(url); ok {
		return v.(ui.ImageSource), nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "image/jpeg,image/png,image/webp;q=0.8,image/*;q=0.5")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36")
	resp, err := a.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gambar HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	bmp, err := ui.DecodeBitmapScaled(raw, 360)
	if err != nil {
		return nil, err
	}
	a.bmpCache.Store(url, bmp)
	return bmp, nil
}

// ---- Loading / error / empty views ----

func (a *app) loadingView(msg string) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(36), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Spinner()
		ui.Text(msg).Style(s.FontSize(13), s.TextColor(colInkMute))
	})
}

func (a *app) errorView(err error, reset func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(36), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text("Gagal memuat").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colDanger))
		ui.Text(err.Error()).Style(s.FontSize(13), s.TextColor(colInkMute), s.MaxWidth(520), s.TextAlign(s.Center))
		ui.Button("Coba lagi").OnClick(reset).Style(plainBtn)
	})
}

func (a *app) emptyView(msg string) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(msg).Style(s.FontSize(13), s.TextColor(colInkMute), s.MaxWidth(420), s.TextAlign(s.Center))
	})
}

// ---- Right panel: Now Playing / queue / lyrics ----

func (a *app) nowPlayingPanel() {
	ui.Column().Style(s.Width(288), s.Height(s.Fill), s.MinHeight(0), s.Radius(20), s.Background(colPanel),
		s.Margin(6, 20, 20, 4), s.PaddingTop(16), s.PaddingLeft(16), s.PaddingRight(16), s.PaddingBottom(96), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(func() string {
				if a.panelTab.Get() == 1 {
					return "Lirik"
				}
				return "Now Playing"
			}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colInk), s.Grow(1))
		})
		ui.Segmented(a.panelTab, "Antrean", "Lirik").FillEqually().Style(s.Width(s.Fill))
		ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Show(func() bool { return a.panelTab.Get() == 0 }, func() {
				a.nowPlayingTab()
			}, func() {
				a.lyricsTab()
			})
		})
	})
}

func (a *app) nowPlayingTab() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(14)).Children(func() {
		a.coverOf(func() string { return a.current.Get().Thumbnail }, 244, 244, 16).
			Style(s.AlignSelf(s.Center), s.Cursor(s.CursorPointer)).OnClick(a.splashOpen)
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Cursor(s.CursorPointer)).
				OnClick(a.splashOpen).Children(func() {
				ui.Text(func() string {
					sc := a.current.Get()
					if sc.Title == "" {
						return "Belum ada lagu"
					}
					return sc.Title
				}).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colInk), s.SingleLine(true))
				ui.Text(func() string {
					if msg := a.errMsg.Get(); msg != "" {
						return msg
					}
					sc := a.current.Get()
					if sc.Artists == "" {
						return "Pilih lagu untuk mulai"
					}
					return sc.Artists
				}).Style(s.FontSize(12), s.TextColor(colInkMute), s.SingleLine(true))
			})
			a.favButtonOf(func() Song { return a.current.Peek() })
		})
		ui.Text(func() string { return fmt.Sprintf("%d lagu di antrean", len(a.queue.Get())) }).
			Style(s.FontSize(11), s.TextColor(colInkMute))
		ui.Show(func() bool { return len(a.queue.Get()) == 0 }, func() {
			ui.Text("Antrean kosong.").Style(s.FontSize(12), s.TextColor(colInkMute), s.PaddingY(6))
		}, func() {
			ui.Column().Style(s.Gap(10), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center)).Children(func() {
					ui.Text("Up next").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colInkMute), s.Grow(1))
					ui.Button("Bersihkan").OnClick(a.clearQueue).Style(seeAllBtn)
				})
				scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.For(func() []QueueItem { return a.upNext() }, func(q QueueItem) int { return q.ID }, func(q QueueItem) {
							a.upNextRow(q)
						})
					})
				})
			})
		})
	})
}

// upNext is the part of the queue after the current song (all of it while
// nothing has played yet).
func (a *app) upNext() []QueueItem {
	q := a.queue.Get()
	idx := a.queueIndex.Get()
	if idx < 0 {
		return q
	}
	if idx+1 >= len(q) {
		return nil
	}
	return q[idx+1:]
}

func (a *app) upNextRow(q QueueItem) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(8), s.Gap(10), s.Align(s.Center), s.Radius(12),
		s.Hover(s.Background(colPanelHov))).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.Cursor(s.CursorPointer)).
			OnClick(func() { a.jumpToQueueItem(q.ID) }).Children(func() {
			a.cover(q.Song.Thumbnail, 38, 38, 8)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
				ui.Text(q.Song.Title).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colInk), s.SingleLine(true))
				ui.Text(q.Song.Artists).Style(s.FontSize(11), s.TextColor(colInkMute), s.SingleLine(true))
			})
			if q.Song.Duration > 0 {
				ui.Text(fmtDuration(float64(q.Song.Duration))).Style(s.FontSize(11), s.TextColor(colInkMute))
			}
		})
		ui.Button("").OnClick(func() { a.removeQueueItem(q.ID) }).Style(smallIconBtn).Label("Hapus dari antrean").
			Tooltip("Hapus dari antrean").Children(func() {
			ui.Icon(iconClose).Style(s.Width(12), s.Height(12))
		})
	})
}

func (a *app) lyricsTab() {
	lyr := ui.NewAsync(func() Song { return a.current.Get() }, a.fetchLyrics)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Show(func() bool { return a.current.Get().VideoID != "" }, func() {
			ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
				ui.Loading(func() { a.loadingView("Memuat lirik…") }, func() {
					scrollArea().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Padding(4, 0, 8, 0), s.Gap(6), s.Width(s.Fill)).Children(func() {
							ui.Text(func() string {
								got := lyr.Get()
								if got.Source != "" {
									return "Lirik • " + got.Source
								}
								return "Lirik"
							}).Style(s.FontSize(11), s.TextColor(colInkMute))
							ui.For(func() []LyricLine { return lyr.Get().Lines }, func(l LyricLine) int { return l.Index }, func(l LyricLine) {
								a.lyricRow(l, lyr)
							})
						})
					})
				})
			})
		}, func() {
			a.emptyView("Putar lagu untuk melihat liriknya.")
		})
	})
}

func (a *app) lyricRow(l LyricLine, lyr *ui.Async[Lyrics]) {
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
	ui.Text(l.Text).Ref(&el).Style(
		s.FontSize(14), s.LineHeight(1.35),
		s.TextColor(func() s.Color {
			got := lyr.Get()
			if got.Synced {
				if active() {
					return s.Hex("#a86a12")
				}
				return colInkMute
			}
			return colInk
		}),
	)
	// Keep the line being sung in view.
	ui.Watch(active, func(on, _ bool) {
		if on && el.Valid() {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		}
	})
}

// ---- Bottom player pill ----

func (a *app) playerBar() {
	ui.Watch(a.volume.Get, func(v, _ float64) {
		a.applyVolume(v)
		a.persist()
	})

	ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1000), s.Height(62), s.Radius(20), s.Background(colBar),
		s.PaddingX(18), s.Gap(12), s.Align(s.Center),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.28)}),
	).Children(func() {
		// What is playing; pressing the cover or title opens the lyrics splash.
		ui.Row().Style(s.Width(196), s.Gap(10), s.Align(s.Center), s.Cursor(s.CursorPointer)).
			OnClick(a.splashOpen).Children(func() {
			a.coverOf(func() string { return a.current.Get().Thumbnail }, 42, 42, 9)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
				ui.Text(func() string {
					sc := a.current.Get()
					if sc.Title == "" {
						return "Belum ada lagu"
					}
					return sc.Title
				}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colBarText), s.SingleLine(true))
				ui.Text(func() string {
					sc := a.current.Get()
					if sc.Artists == "" {
						return "Pilih lagu untuk mulai"
					}
					return sc.Artists
				}).Style(s.FontSize(11), s.TextColor(colBarMute), s.SingleLine(true))
			})
		})

		// Transport.
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.Button("").OnClick(a.prev).Style(barIconBtn).Label("Sebelumnya").Tooltip("Sebelumnya").Children(func() {
				ui.Icon(iconPrev).Style(s.Width(16), s.Height(16))
			})
			ui.Button("").OnClick(a.togglePlay).Style(barPlayBtn).Label(func() string {
				if a.playing.Get() {
					return "Jeda"
				}
				return "Putar"
			}).Children(func() {
				ui.Show(func() bool { return a.buffering.Get() }, func() {
					ui.Text("…").Style(s.FontSize(14), s.FontWeight(s.Bold))
				}, func() {
					ui.Show(func() bool { return a.playing.Get() }, func() {
						ui.Icon(iconPause).Style(s.Width(13), s.Height(13))
					}, func() {
						ui.Icon(iconPlay).Style(s.Width(13), s.Height(13))
					})
				})
			})
			ui.Button("").OnClick(a.next).Style(barIconBtn).Label("Berikutnya").Tooltip("Berikutnya").Children(func() {
				ui.Icon(iconNext).Style(s.Width(16), s.Height(16))
			})
		})

		a.waveform()

		ui.Text(func() string {
			return fmtDuration(a.position.Get()) + " / " + fmtDuration(a.duration.Get())
		}).Style(s.FontSize(11), s.TextColor(colBarMute), s.Width(84), s.TextAlign(s.Center))

		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.Button("").OnClick(a.toggleShuffle).Style(barIconBtn, s.When(func() bool { return a.shuffle.Get() },
				s.Of(s.Background(colBarHover), s.TextColor(colAccent)))).Label("Acak").Tooltip("Acak").Children(func() {
				ui.Icon(iconShuffle).Style(s.Width(16), s.Height(16))
			})
			ui.Button("").OnClick(a.cycleRepeat).Style(barIconBtn, s.When(func() bool { return a.repeat.Get() != "off" && a.repeat.Get() != "" },
				s.Of(s.Background(colBarHover), s.TextColor(colAccent)))).Label("Ulangi").Tooltip("Ulangi").Children(func() {
				ui.Show(func() bool { return a.repeat.Get() == "one" }, func() {
					ui.Icon(iconRepeatOne).Style(s.Width(16), s.Height(16))
				}, func() {
					ui.Icon(iconRepeat).Style(s.Width(16), s.Height(16))
				})
			})
			ui.Button("").OnClick(func() { a.openPanel(1) }).Style(barIconBtn, s.When(func() bool { return a.panelTab.Get() == 1 },
				s.Of(s.Background(colBarHover), s.TextColor(colAccent)))).Label("Lirik").Tooltip("Lirik").Children(func() {
				ui.Icon(iconMic).Style(s.Width(16), s.Height(16))
			})
			ui.Button("").OnClick(func() { a.openPanel(0) }).Style(barIconBtn, s.When(func() bool { return a.panelTab.Get() == 0 },
				s.Of(s.Background(colBarHover), s.TextColor(colAccent)))).Label("Antrean").Tooltip("Antrean").Children(func() {
				ui.Icon(iconQueue).Style(s.Width(16), s.Height(16))
			})
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.PaddingLeft(6)).Children(func() {
				ui.Icon(iconVolume).Style(s.Width(16), s.Height(16), s.TextColor(colBarMute))
				a.volumeControl()
			})
		})
	})
}

// volumeControl is the pill's volume bar: a slim track filled in the accent
// colour with a small round thumb, so it matches the pill instead of the
// system's blue slider.
func (a *app) volumeControl() {
	el := ui.SliderBase(a.volume, 0, 1).Label("Volume").
		Style(s.Width(80), s.Height(24), s.Cursor(s.CursorPointer))
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		v := float32(a.volume.Peek())
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		trackY := r.Y + r.H/2 - 2
		p.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W, H: 4}, s.RGBA(255, 255, 255, 0.16), 2)
		if v > 0 {
			p.Fill(ui.Rect{X: r.X, Y: trackY, W: max(4, r.W*v), H: 4}, colAccent, 2)
		}
		cx := r.X + r.W*v
		p.Fill(ui.Rect{X: cx - 5, Y: r.Y + r.H/2 - 5, W: 10, H: 10}, colBarText, 5)
	})
	ui.Effect(func() {
		a.volume.Get()
		el.Repaint()
	})
}

// waveform draws a decorative bar visualizer driven by the playback
// position and colored by progress; pressing or dragging on it seeks.
func (a *app) waveform() {
	const bars = 40
	var el ui.Element
	ui.Row().Style(s.Grow(1), s.MinWidth(100), s.MaxWidth(300), s.Height(30), s.Gap(3),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
		Ref(&el).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress && ev.Kind != ui.PointerMove {
				return
			}
			if ev.Kind == ui.PointerMove && ev.Button != 0 {
				return
			}
			w := el.Bounds().W
			if w <= 0 {
				return
			}
			a.seekFraction(float64(ev.X / w))
		}).Children(func() {
		for i := 0; i < bars; i++ {
			idx := i
			frac := float32(idx) / float32(bars-1)
			ui.Box().Style(s.Width(3.2), s.Radius(2),
				s.Height(func() float32 {
					h := a.waveHeight(idx)
					if a.current.Get().VideoID == "" {
						return 4 + h*10
					}
					if a.playing.Get() {
						pos := a.position.Get()
						h *= float32(0.86 + 0.14*math.Abs(math.Sin(pos*2.2+float64(idx)*0.6)))
					}
					return 4 + h*26
				}),
				s.Background(func() s.Color {
					d := a.duration.Get()
					if d > 0 && float32(a.position.Get()/d) >= frac {
						return colAccent
					}
					return colBarIdle
				}),
			)
		}
	})
}

func (a *app) openPanel(tab int) {
	a.panelTab.Set(tab)
}

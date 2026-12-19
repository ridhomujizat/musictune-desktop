package main

import (
	"context"
	"fmt"
	"io"
	"net/http"

	_ "golang.org/x/image/webp"

	"github.com/egoist/mygo/ui"
	s "github.com/egoist/mygo/style"
)

// Shared styles: made once, used by every element that looks that way.
var (
	fillColumn = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
	sidebarCol = s.Of(s.Width(210), s.Height(s.Fill), s.MinHeight(0), s.Padding(12), s.Gap(4),
		s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border))
	navRow = s.Of(s.Width(s.Fill), s.PaddingX(12), s.PaddingY(9), s.Radius(8),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	navRowActive    = s.Of(s.Background(s.Palette.SurfacePressed))
	mutedText       = s.Of(s.TextColor(s.Palette.TextMuted))
	cardStyle       = s.Of(s.Width(150), s.Gap(6), s.Padding(8), s.Radius(10), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	resultRowStyle = s.Of(s.Width(s.Fill), s.Padding(8), s.Gap(10), s.Align(s.Center), s.Radius(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	songRowStyle = s.Of(s.Width(s.Fill), s.PaddingY(6), s.PaddingX(8), s.Gap(10), s.Align(s.Center), s.Radius(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	playerBarStyle = s.Of(s.Width(s.Fill), s.Padding(10, 16, 10, 16), s.Gap(6),
		s.Background(s.Palette.Surface), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
	panelStyle = s.Of(s.Width(340), s.Height(s.Fill), s.MinHeight(0),
		s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border))
	smallBtn = s.Of(s.Width(32), s.Height(30), s.Padding(0))
	ctrlBtn  = s.Of(s.Width(40), s.Height(36), s.Padding(0))
	barBtn   = s.Of(s.PaddingX(10), s.PaddingY(6))
)

// view makes the window's interface. It runs once, as the window opens.
func (a *app) view() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			a.sidebar()
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				a.pages()
			})
			a.sidePanel()
		})
		a.playerBar()
	})
}

// ---- Sidebar ----

func (a *app) sidebar() {
	ui.Column().Style(sidebarCol).Children(func() {
		ui.Text("Musictune Desktop").Style(s.FontSize(19), s.FontWeight(s.Bold), s.PaddingX(6), s.PaddingY(10))
		a.navItem("Beranda", route{Page: "home"})
		a.navItem("Cari", route{Page: "search"})
		a.navItem("Disukai", route{Page: "favorites"})
		ui.Show(func() bool { return a.loggedIn.Get() }, func() {
			a.navItem("Lagu yang disukai", route{Page: "browse", ID: "VLLM"})
		})
		ui.Spacer()
		a.navItem("Akun & Pengaturan", route{Page: "settings"})
	})
}

func (a *app) navItem(label string, r route) {
	ui.Row().Style(navRow,
		s.When(func() bool { return a.route.Get() == r }, navRowActive),
	).OnClick(func() { a.navigate(r) }).Children(func() {
		ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Medium))
	})
}

// ---- Pages ----

func (a *app) pages() {
	ui.DynamicOn(func() route { return a.route.Get() }, func(r route) {
		switch r.Page {
		case "home":
			a.homePage()
		case "search":
			a.searchPage()
		case "browse":
			a.browsePage(r)
		case "favorites":
			a.favoritesPage()
		case "settings":
			a.settingsPage()
		default:
			a.homePage()
		}
	})
}

func (a *app) pageHeader(title string) {
	ui.Column().Style(s.PaddingLeft(24), s.PaddingRight(24), s.PaddingTop(18), s.PaddingBottom(10), s.Gap(2)).Children(func() {
		ui.Text(title).Style(s.FontSize(24), s.FontWeight(s.Bold))
	})
}

func (a *app) homePage() {
	home := ui.NewAsync(func() bool { return a.loggedIn.Get() }, func(ctx context.Context, _ bool) (HomePage, error) {
		return a.fetchHome(ctx)
	})
	ui.Column().Style(fillColumn).Children(func() {
		a.pageHeader("Beranda")
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
				ui.Loading(func() { a.loadingView("Memuat beranda…") }, func() {
					ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.PaddingBottom(16)).Children(func() {
							ui.For(func() []Shelf { return home.Get().Shelves }, func(sh Shelf) string { return sh.UID }, func(sh Shelf) {
								a.shelfView(sh)
							})
						})
					})
				})
			})
		})
	})
}

func (a *app) shelfView(sh Shelf) {
	ui.Column().Style(s.Gap(8), s.PaddingTop(6)).Children(func() {
		if sh.Title != "" {
			ui.Text(sh.Title).Style(s.FontSize(19), s.FontWeight(s.Bold), s.PaddingX(24))
		}
		ui.Row().Style(s.Overflow(s.ScrollX), s.Gap(6), s.PaddingX(16), s.PaddingBottom(6), s.Align(s.Start)).Children(func() {
			for _, it := range sh.Items {
				a.card(it)
			}
		})
	})
}

func (a *app) card(it RowItem) {
	ui.Column().Style(cardStyle).OnClick(func() { a.openRow(it) }).Children(func() {
		a.cover(it.Thumbnail, 134, 134, 8)
		ui.Text(it.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
		ui.Text(it.Subtitle).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

func (a *app) searchPage() {
	results := ui.NewAsync(func() string { return a.searchQuery.Get() }, func(ctx context.Context, q string) ([]RowItem, error) {
		if q == "" {
			return nil, nil
		}
		return a.fetchSearch(ctx, q)
	})
	ui.Column().Style(fillColumn).Children(func() {
		a.pageHeader("Cari")
		ui.Row().Style(s.PaddingX(24), s.PaddingBottom(12), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.searchDraft).Placeholder("Cari lagu, album, artis…").Search().OnSubmit(a.submitSearch).
				Style(s.Grow(1), s.MaxWidth(520))
			ui.PrimaryButton("Cari sekarang").OnClick(a.submitSearch)
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return a.searchQuery.Get() != "" }, func() {
				ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
					ui.Loading(func() { a.loadingView("Mencari…") }, func() {
						ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.PaddingX(16), s.PaddingBottom(16), s.Gap(2)).Children(func() {
								ui.For(func() []RowItem { return results.Get() }, func(r RowItem) string { return r.UID }, func(r RowItem) {
									a.resultRow(r)
								})
							})
						})
					})
				})
			}, func() {
				a.emptyView("Ketik judul lagu, album, atau artis, lalu tekan Enter.")
			})
		})
	})
}

func (a *app) resultRow(r RowItem) {
	ui.Row().Style(resultRowStyle).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.Cursor(s.CursorPointer)).
			OnClick(func() { a.openRow(r) }).Children(func() {
			a.cover(r.Thumbnail, 48, 48, 6)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(r.Title).Style(s.FontSize(14), s.FontWeight(s.Medium), s.SingleLine(true))
				ui.Column().Style(s.Gap(0)).Children(func() {
					sub := r.Subtitle
					if r.Kind != "song" {
						sub = kindLabel(r.Kind) + " • " + sub
					}
					ui.Text(sub).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
			})
		})
		if r.Duration > 0 {
			ui.Text(fmtDuration(float64(r.Duration))).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
		if r.Kind == "song" {
			song := rowToSong(r)
			a.favButton(song)
			ui.Button("＋").OnClick(func() { a.enqueue(song) }).Style(smallBtn).Label("Tambah ke antrean")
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
	ui.Column().Style(fillColumn).Children(func() {
		ui.Row().Style(s.PaddingX(24), s.PaddingTop(14), s.PaddingBottom(4), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button("← Kembali").OnClick(a.goBack).Style(s.PaddingX(12), s.PaddingY(6))
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
				ui.Loading(func() { a.loadingView("Memuat…") }, func() {
					ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Padding(24), s.PaddingTop(10), s.Gap(18)).Children(func() {
							ui.Row().Style(s.Gap(18), s.Align(s.Center)).Children(func() {
								a.coverOf(func() string { return page.Get().Thumbnail }, 150, 150, 10)
								ui.Column().Style(s.Gap(6), s.Grow(1), s.MinWidth(0)).Children(func() {
									ui.Text(func() string { return page.Get().Title }).Style(s.FontSize(26), s.FontWeight(s.Bold), s.SingleLine(true))
									ui.Text(func() string { return page.Get().Subtitle }).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
									ui.Row().Style(s.Gap(8), s.PaddingTop(6)).Children(func() {
										ui.PrimaryButton("▶ Putar semua").
											Disabled(func() bool { return len(page.Get().Songs) == 0 }).
											OnClick(func() {
												if p := page.Get(); len(p.Songs) > 0 {
													a.playFromContext(p.Songs[0].ContextID, 0)
												}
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
										ui.Text(sh.Title).Style(s.FontSize(18), s.FontWeight(s.Bold))
									}
									ui.Row().Style(s.Overflow(s.ScrollX), s.Gap(6), s.PaddingBottom(4), s.Align(s.Start)).Children(func() {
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
	ui.Column().Style(fillColumn).Children(func() {
		a.pageHeader("Disukai")
		ui.Show(func() bool { return len(a.favorites.Get()) > 0 }, func() {
			ui.Row().Style(s.PaddingX(24), s.PaddingBottom(10)).Children(func() {
				ui.PrimaryButton("▶ Putar semua").OnClick(func() {
					songs := a.favorites.Peek()
					if len(songs) > 0 {
						a.playList(songs, 0)
					}
				})
			})
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.PaddingX(16), s.PaddingBottom(16), s.Gap(2)).Children(func() {
					ui.For(a.favorites, func(sc Song) string { return sc.VideoID }, func(sc Song) {
						a.songRow(sc)
					})
				})
			})
		}, func() {
			a.emptyView("Belum ada lagu yang disukai. Tekan ♡ di lagu mana pun.")
		})
	})
}

func (a *app) settingsPage() {
	ui.Column().Style(fillColumn).Children(func() {
		a.pageHeader("Akun & Pengaturan")
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.PaddingX(24), s.PaddingBottom(24), s.Gap(18), s.MaxWidth(640)).Children(func() {
				ui.Column().Style(s.Gap(10)).Children(func() {
					ui.Text("Akun YouTube Music").Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.Show(func() bool { return a.loggedIn.Get() }, func() {
						ui.Column().Style(s.Gap(8)).Children(func() {
							ui.Text(func() string { return a.accountName.Get() }).Style(s.FontSize(16), s.FontWeight(s.Semibold))
							ui.Text(func() string { return a.accountEmail.Get() }).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
							ui.Row().Children(func() {
								ui.Button("Keluar").OnClick(a.logout)
							})
						})
					}, func() {
						ui.Column().Style(s.Gap(10)).Children(func() {
							ui.Text("Masuk dengan akun Google lewat Chrome/Edge/Brave (profil terpisah, jadi passkey dan 2FA jalan): login di browser sampai halaman YouTube Music terbuka, tutup window browser itu, lalu app otomatis mengambil sesinya.").
								Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxWidth(560))
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.PrimaryButton("Masuk dengan Google (buka Chrome)").OnClick(a.startBrowserLogin)
								ui.Button("Login lewat window app (cadangan)").OnClick(a.openGoogleLogin)
								ui.Show(func() bool { return a.loginBusy.Get() }, func() {
									ui.Spinner()
									ui.Text("Menyambungkan akun…").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
								})
							})
							ui.Show(func() bool { return a.browserWaiting.Get() }, func() {
								ui.Column().Style(s.Gap(8), s.Padding(14), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.MaxWidth(540)).
									Children(func() {
										ui.Text(func() string { return "Login lewat " + a.browserName.Get() }).Style(s.FontSize(14), s.FontWeight(s.Semibold))
										ui.Show(func() bool { return a.browserPhase.Get() == "signin" }, func() {
											ui.Text("Window browser terbuka untuk login Google (passkey dan 2FA didukung). Setelah sampai di halaman YouTube Music, TUTUP window browser tersebut supaya app bisa membaca sesinya.").
												Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxWidth(520))
											ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
												ui.Spinner()
												ui.Text("Menunggu window browser ditutup…").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
												ui.Button("Batal").OnClick(a.cancelBrowserLogin)
											})
										}, func() {
											ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
												ui.Spinner()
												ui.Text("Membaca sesi login dari browser…").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
												ui.Button("Batal").OnClick(a.cancelBrowserLogin)
											})
										})
									})
							})
							ui.Show(func() bool { return a.loginErr.Get() != "" }, func() {
								ui.Text(func() string { return a.loginErr.Get() }).
									Style(s.FontSize(13), s.TextColor(s.Palette.Danger), s.MaxWidth(560))
							})
							ui.Text("Tombol cadangan \"Login lewat window app\" memakai webview yang tidak bisa passkey: kalau Google meminta passkey, klik \"Try another way\" → \"Enter your password\". Untuk passkey, pakai tombol Chrome di atas.").
								Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxWidth(560))
						})
						ui.Divider()
						ui.Column().Style(s.Gap(8)).Children(func() {
							ui.Text("Atau tempel cookie YouTube Music secara manual:").
								Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
							ui.TextArea(a.cookieDraft).Placeholder("SAPISID=…; __Secure-3PSID=…; LOGIN_INFO=…").
								Style(s.MinHeight(80), s.Width(s.Fill))
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Button(func() string {
									if a.loginBusy.Get() {
										return "Memeriksa…"
									}
									return "Masuk dengan cookie"
								}).Disabled(func() bool { return a.loginBusy.Get() }).OnClick(a.login)
							})
							ui.Text("Cara ambil: buka music.youtube.com lalu login, buka DevTools → Application → Cookies, salin cookie yang ada (SAPISID, __Secure-3PSID, LOGIN_INFO).").
								Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxWidth(560))
						})
					})
				})
				ui.Divider()
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text("Tentang").Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.Text("Musictune Desktop — port desktop ArchiveTune (Android) dengan MyGo. Pemutar YouTube Music dengan beranda, pencarian, antrean, lirik, dan lagu disukai.").
						Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxWidth(560))
				})
			})
		})
	})
}

// ---- Shared row / image components ----

func (a *app) songRow(sc Song) {
	ui.Row().Style(songRowStyle).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.Cursor(s.CursorPointer)).
			OnClick(func() { a.playRowSong(sc) }).Children(func() {
			a.cover(sc.Thumbnail, 42, 42, 6)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(sc.Title).Style(s.FontSize(14), s.FontWeight(s.Medium), s.SingleLine(true))
				ui.Text(sc.Artists).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
		})
		if sc.Duration > 0 {
			ui.Text(fmtDuration(float64(sc.Duration))).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
		a.favButton(sc)
		ui.Button("＋").OnClick(func() { a.enqueue(sc) }).Style(smallBtn).Label("Tambah ke antrean")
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

func (a *app) favButton(sc Song) ui.Element {
	return ui.Button(func() string {
		if a.isFavorite(sc.VideoID) {
			return "♥"
		}
		return "♡"
	}).OnClick(func() { a.toggleFavorite(sc) }).Style(smallBtn).Label("Suka")
}

func (a *app) favButtonOf(song func() Song) ui.Element {
	return ui.Button(func() string {
		if a.isFavorite(song().VideoID) {
			return "♥"
		}
		return "♡"
	}).OnClick(func() { a.toggleFavorite(song()) }).Style(smallBtn).Label("Suka")
}

// coverOf shows the picture a function gives, fetching and decoding it off
// the main thread, with a placeholder while it loads or when there is none.
func (a *app) coverOf(url func() string, w, h, radius float32) ui.Element {
	el := ui.Box().Style(s.Width(w), s.Height(h), s.Radius(radius), s.Background(s.Palette.Surface), s.Overflow(s.Clip))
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
		ui.Text("♪").Style(s.FontSize(size/2.6), s.TextColor(s.Palette.TextMuted))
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
	bmp, err := ui.DecodeBitmapScaled(raw, 320)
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
		ui.Text(msg).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *app) errorView(err error, reset func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(36), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text("Gagal memuat").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Danger))
		ui.Text(err.Error()).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxWidth(520), s.TextAlign(s.Center))
		ui.Button("Coba lagi").OnClick(reset)
	})
}

func (a *app) emptyView(msg string) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(msg).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.MaxWidth(420), s.TextAlign(s.Center))
	})
}

// ---- Player bar ----

func (a *app) playerBar() {
	ui.Watch(a.volume.Get, func(v, _ float64) { a.applyVolume(v) })
	ui.Watch(func() float64 {
		d := a.duration.Get()
		if d <= 0 {
			return 0
		}
		return a.position.Get() / d
	}, func(frac, _ float64) {
		if a.isSeeking() {
			return
		}
		a.seekFrac.Set(frac)
	})

	ui.Column().Style(playerBarStyle).Children(func() {
		ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
			// Left: what is playing.
			ui.Row().Style(s.Width(300), s.Gap(12), s.Align(s.Center)).Children(func() {
				a.coverOf(func() string { return a.current.Get().Thumbnail }, 48, 48, 6)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(func() string {
						sc := a.current.Get()
						if sc.Title == "" {
							return "Belum ada lagu"
						}
						return sc.Title
					}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true))
					ui.Text(func() string {
						if msg := a.errMsg.Get(); msg != "" {
							return msg
						}
						sc := a.current.Get()
						if sc.Artists == "" {
							return "Pilih lagu untuk mulai"
						}
						return sc.Artists
					}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
				a.favButtonOf(func() Song { return a.current.Peek() })
			})

			// Center: controls and progress.
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Button("⏮").OnClick(a.prev).Style(ctrlBtn).Label("Sebelumnya")
					ui.PrimaryButton(func() string {
						if a.buffering.Get() {
							return "…"
						}
						if a.playing.Get() {
							return "⏸"
						}
						return "▶"
					}).OnClick(a.togglePlay).Style(ctrlBtn).
						Label(func() string {
							if a.playing.Get() {
								return "Jeda"
							}
							return "Putar"
						})
					ui.Button("⏭").OnClick(a.next).Style(ctrlBtn).Label("Berikutnya")
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(func() string { return fmtDuration(a.position.Get()) }).
						Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(40), s.TextAlign(s.End))
					ui.Slider(a.seekFrac, 0, 1).
						OnPointer(func(ev ui.PointerEvent) {
							switch ev.Kind {
							case ui.PointerPress:
								a.setSeeking(true)
							case ui.PointerRelease, ui.PointerCancel:
								a.setSeeking(false)
							}
						}).
						OnChange(func() { a.seekFraction(a.seekFrac.Peek()) }).
						Style(s.Grow(1))
					ui.Text(func() string { return fmtDuration(a.duration.Get()) }).
						Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(40))
				})
			})

			// Right: volume and panels.
			ui.Row().Style(s.Width(300), s.Gap(8), s.Align(s.Center), s.Justify(s.End)).Children(func() {
				ui.Text("Vol").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Slider(a.volume, 0, 1).OnChange(a.persist).Style(s.Width(80))
				ui.Button("Lirik").OnClick(func() { a.openPanel(1) }).Style(barBtn)
				ui.Button("Antrean").OnClick(func() { a.openPanel(0) }).Style(barBtn)
			})
		})
	})
}

func (a *app) openPanel(tab int) {
	a.panelTab.Set(tab)
	a.panelOpen.Set(true)
}

// ---- Side panel: queue and lyrics ----

func (a *app) sidePanel() {
	ui.Show(func() bool { return a.panelOpen.Get() }, func() {
		ui.Column().Style(panelStyle).Children(func() {
			ui.Row().Style(s.Padding(10), s.Gap(8), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Segmented(a.panelTab, "Antrean", "Lirik").FillEqually().Style(s.Grow(1))
				ui.Button("✕").OnClick(func() { a.panelOpen.Set(false) }).Style(smallBtn).Label("Tutup panel")
			})
			ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Show(func() bool { return a.panelTab.Get() == 0 }, func() {
					a.queuePanel()
				}, func() {
					a.lyricsPanel()
				})
			})
		})
	})
}

func (a *app) queuePanel() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Padding(10), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%d lagu di antrean", len(a.queue.Get())) }).
				Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Button(func() string {
				if a.shuffle.Get() {
					return "Acak: nyala"
				}
				return "Acak"
			}).OnClick(a.toggleShuffle).Style(s.PaddingX(8), s.PaddingY(4))
			ui.Button(func() string {
				switch a.repeat.Get() {
				case "all":
					return "Ulangi: semua"
				case "one":
					return "Ulangi: satu"
				default:
					return "Ulangi"
				}
			}).OnClick(a.cycleRepeat).Style(s.PaddingX(8), s.PaddingY(4))
			ui.Button("Bersihkan").OnClick(a.clearQueue).Style(s.PaddingX(8), s.PaddingY(4))
		})
		ui.Show(func() bool { return len(a.queue.Get()) == 0 }, func() {
			a.emptyView("Antrean kosong.")
		}, func() {
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.PaddingX(8), s.PaddingBottom(8), s.Gap(2)).Children(func() {
					ui.For(a.queue, func(q QueueItem) int { return q.ID }, func(q QueueItem) {
						a.queueRow(q)
					})
				})
			})
		})
	})
}

func (a *app) queueRow(q QueueItem) {
	ui.Row().Style(songRowStyle, s.PaddingX(6), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer)).
			OnClick(func() { a.jumpToQueueItem(q.ID) }).Children(func() {
			a.cover(q.Song.Thumbnail, 36, 36, 5)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
				ui.Text(q.Song.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
				ui.Text(q.Song.Artists).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
		})
		ui.Button("✕").OnClick(func() { a.removeQueueItem(q.ID) }).Style(s.Width(28), s.Height(28), s.Padding(0)).Label("Hapus dari antrean")
	})
}

func (a *app) lyricsPanel() {
	lyr := ui.NewAsync(func() Song { return a.current.Get() }, a.fetchLyrics)
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Show(func() bool { return a.current.Get().VideoID != "" }, func() {
			ui.Errored(func(err error, reset func()) { a.errorView(err, reset) }, func() {
				ui.Loading(func() { a.loadingView("Memuat lirik…") }, func() {
					ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Padding(16), s.Gap(8), s.Width(s.Fill)).Children(func() {
							ui.Text(func() string {
								got := lyr.Get()
								if got.Source != "" {
									return "Lirik • " + got.Source
								}
								return "Lirik"
							}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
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
		s.FontSize(15), s.LineHeight(1.35),
		s.TextColor(func() s.Color {
			got := lyr.Get()
			if got.Synced {
				if active() {
					return s.Palette.Accent
				}
				return s.Palette.TextMuted
			}
			return s.Palette.Text
		}),
	)
	// Keep the line being sung in view.
	ui.Watch(active, func(on, _ bool) {
		if on && el.Valid() {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		}
	})
}

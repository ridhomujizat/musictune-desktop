package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// musicService is the music backend the app talks to: InnerTube in the
// app, a fake in tests.
type musicService interface {
	Home(ctx context.Context, params string) (HomePage, error)
	Explore(ctx context.Context) (ExplorePage, error)
	MoodsGenres(ctx context.Context) ([]NavGroup, error)
	Library(ctx context.Context, kind string) ([]RowItem, error)
	Search(ctx context.Context, query string) ([]RowItem, error)
	Browse(ctx context.Context, id, params string) (BrowsePage, error)
	UpNext(ctx context.Context, videoID string, limit int) ([]Song, error)
	Stream(ctx context.Context, videoID string) (StreamInfo, error)
	YouTubeLyrics(ctx context.Context, videoID string) (Lyrics, error)
	LrcLib(ctx context.Context, song Song) (Lyrics, error)
	Account(ctx context.Context) (AccountInfo, error)
}

// route is the page shown in the main area. It is comparable, so it keys
// ui.DynamicOn.
type route struct {
	Page   string // home, search, browse, explore, moods, library, stats, favorites, recent, settings
	ID     string
	Params string
}

// QueueItem is one entry of the queue, with an ID unique in the queue.
type QueueItem struct {
	ID   int
	Song Song
	// Auto marks a song the app added from YouTube Music's radio after the
	// songs the user chose, so shuffle leaves it out.
	Auto bool
	// AutoStart marks the first radio song, where the Autoplay section of
	// the queue starts.
	AutoStart bool
}

type app struct {
	svc   musicService // what fetches music
	it    *InnerTube   // the live client, for calls made outside the view (login)
	store *stateStore
	win   *mygo.Window
	http  *http.Client

	// Signals the view binds to.
	route      *ui.Signal[route]
	current    *ui.Signal[Song]
	queue      *ui.Signal[[]QueueItem]
	queueIndex *ui.Signal[int]
	playing    *ui.Signal[bool]
	buffering  *ui.Signal[bool]
	position   *ui.Signal[float64]
	duration   *ui.Signal[float64]
	volume     *ui.Signal[float64]
	shuffle    *ui.Signal[bool]
	repeat     *ui.Signal[string]
	seekFrac   *ui.Signal[float64]
	favorites  *ui.Signal[[]Song]
	recent     *ui.Signal[[]Song]
	panelOpen  *ui.Signal[bool]
	panelTab   *ui.Signal[int]
	errMsg     *ui.Signal[string]

	loggedIn       *ui.Signal[bool]
	sessionExpired *ui.Signal[bool]
	accountName    *ui.Signal[string]
	accountEmail   *ui.Signal[string]
	accountAvatar  *ui.Signal[string]
	cookie         *ui.Signal[string]
	cookieDraft    *ui.Signal[string]
	loginBusy      *ui.Signal[bool]
	loginErr       *ui.Signal[string]

	homeTab  *ui.Signal[int]
	homeChip *ui.Signal[Chip]
	stats    *ui.Signal[[]PlayStat]

	searchDraft   *ui.Signal[string]
	searchQuery   *ui.Signal[string]
	searchFilter  *ui.Signal[string]
	searchDiscTab *ui.Signal[int]
	libraryTab    *ui.Signal[int]

	// Lyrics splash mode and the cover colour it wears.
	lyricsMode *ui.Signal[bool]
	accent     *ui.Signal[[3]uint8]

	// Overlay scroll bars, one per scroll area, kept by key.
	scrollBars   map[string]*scrollBarState
	scrollBarsMu sync.Mutex

	// Waveform bars of the playing song, decoded off the UI thread.
	wave      *ui.Signal[[]float32]
	waveMu    sync.Mutex
	waveCache map[string][]float32

	// Playback engine, guarded by mu.
	mu         sync.Mutex
	pl         *audio.Player
	reader     *rangeReader
	media      *mediaSource // the current song's bytes, kept across resumes
	playCancel context.CancelFunc
	playGen    atomic.Int64
	durSec     float64
	// prematureResumes counts how many times the current track has been
	// picked up after its stream broke off mid-song.
	prematureResumes int
	seeking          atomic.Bool

	nextQueueID atomic.Int64

	// YouTube Music's radio for the queue: the songs still to append as the
	// user nears the end, guarded by radioMu. queueGen bumps whenever the
	// queue is replaced, so a late radio answer never lands in a new queue.
	radioMu      sync.Mutex
	radioPending []Song
	queueGen     atomic.Int64

	// Play list contexts: the songs behind a shelf, album, playlist or
	// search result, so clicking a row plays that list as its queue.
	ctxMu    sync.Mutex
	ctxSeq   int64
	contexts map[string][]Song

	// Cover art, decoded once per URL.
	bmpCache sync.Map

	// History of routes for the back button. The main thread only.
	history   []route
	canGoBack *ui.Signal[bool]

	// The Google sign-in window, while open. The main thread only.
	loginWin     *mygo.Window
	loginSession *loginSession

	// Browser sign-in (Chrome/Edge/Brave login, cookies read through the
	// DevTools protocol), guarded by browserMu.
	browserMu      sync.Mutex
	profileMu      sync.Mutex // one browser at a time on the sign-in profile
	sessionBusy    atomic.Bool
	browserCancel  context.CancelFunc
	browserWaiting *ui.Signal[bool]
	browserName    *ui.Signal[string]
	browserPhase   *ui.Signal[string]

	// authGen bumps on every sign-in and sign-out, so pages fetched with
	// the old session (or none) load again with the new one.
	authGen *ui.Signal[int]
}

func newApp(svc musicService, st *stateStore) *app {
	if st == nil {
		st = loadStore("")
	}
	saved := st.Snapshot()
	s := svc
	if it, ok := svc.(*InnerTube); ok {
		it.SetCookie(saved.Cookie)
	}
	signedIn := saved.AccountName != "" && saved.Cookie != ""
	a := &app{
		svc:   s,
		store: st,
		http:  &http.Client{Timeout: 25 * time.Second},
		route: ui.NewSignal(route{Page: "home"}),

		current:    ui.NewSignal(Song{}),
		queue:      ui.NewSignalFunc([]QueueItem(nil), slices.Equal),
		queueIndex: ui.NewSignal(-1),
		playing:    ui.NewSignal(false),
		buffering:  ui.NewSignal(false),
		position:   ui.NewSignal(0.0),
		duration:   ui.NewSignal(0.0),
		volume:     ui.NewSignal(saved.Volume),
		shuffle:    ui.NewSignal(saved.Shuffle),
		repeat:     ui.NewSignal(saved.Repeat),
		seekFrac:   ui.NewSignal(0.0),
		favorites:  ui.NewSignalFunc(saved.Favorites, slices.Equal),
		recent:     ui.NewSignalFunc(saved.Recent, slices.Equal),
		panelOpen:  ui.NewSignal(false),
		panelTab:   ui.NewSignal(0),
		errMsg:     ui.NewSignal(""),

		loggedIn:       ui.NewSignal(signedIn),
		sessionExpired: ui.NewSignal(false),
		authGen:        ui.NewSignal(0),
		accountName:    ui.NewSignal(saved.AccountName),
		accountEmail:   ui.NewSignal(saved.AccountEmail),
		accountAvatar:  ui.NewSignal(saved.AccountAvatar),
		cookie:         ui.NewSignal(saved.Cookie),
		cookieDraft:    ui.NewSignal(""),
		loginBusy:      ui.NewSignal(false),
		loginErr:       ui.NewSignal(""),

		browserWaiting: ui.NewSignal(false),
		browserName:    ui.NewSignal(""),
		browserPhase:   ui.NewSignal(""),

		homeTab:  ui.NewSignal(0),
		homeChip: ui.NewSignal(Chip{}),
		stats:    ui.NewSignalFunc(saved.Stats, slices.Equal),

		searchDraft:   ui.NewSignal(""),
		searchQuery:   ui.NewSignal(""),
		searchFilter:  ui.NewSignal(""),
		searchDiscTab: ui.NewSignal(0),
		libraryTab:    ui.NewSignal(0),

		lyricsMode: ui.NewSignal(false),
		accent:     ui.NewSignal([3]uint8{92, 80, 70}),

		wave:      ui.NewSignalFunc([]float32(nil), slices.Equal),
		waveCache: map[string][]float32{},

		contexts:  map[string][]Song{},
		canGoBack: ui.NewSignal(false),
	}
	if it, ok := svc.(*InnerTube); ok {
		a.it = it
	}
	// Volumes stored before the default existed could be zero; keep the
	// default when there was no file at all.
	if saved.Volume == 0 && saved.Cookie == "" && len(saved.Favorites) == 0 {
		a.volume.Set(0.8)
	}
	return a
}

// post runs fn on the window's main thread, where signals are written. In
// tests, with no window, it runs fn directly.
func (a *app) post(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// persist saves the app's settings to disk.
func (a *app) persist() {
	a.store.Save(settings{
		Cookie:        a.cookie.Peek(),
		Volume:        a.volume.Peek(),
		Favorites:     a.favorites.Peek(),
		Recent:        a.recent.Peek(),
		Shuffle:       a.shuffle.Peek(),
		Repeat:        a.repeat.Peek(),
		AccountName:   a.accountName.Peek(),
		AccountEmail:  a.accountEmail.Peek(),
		AccountAvatar: a.accountAvatar.Peek(),
		Stats:         a.stats.Peek(),
	})
}

// ---- Navigation ----

func (a *app) navigate(r route) {
	if cur := a.route.Peek(); cur != r {
		a.history = append(a.history, cur)
		a.canGoBack.Set(len(a.history) > 0)
	}
	a.route.Set(r)
}

func (a *app) goBack() {
	if len(a.history) == 0 {
		a.canGoBack.Set(false)
		a.route.Set(route{Page: "home"})
		return
	}
	last := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.canGoBack.Set(len(a.history) > 0)
	a.route.Set(last)
}

// openNav follows an Explore or Moods & genres shortcut button.
func (a *app) openNav(nb NavButton) {
	if nb.BrowseID == "" {
		return
	}
	if nb.BrowseID == "FEmusic_moods_and_genres" && nb.Params == "" {
		a.navigate(route{Page: "moods"})
		return
	}
	a.navigate(route{Page: "browse", ID: nb.BrowseID, Params: nb.Params})
}

// openRow does what clicking a card or result row does: play a song, or
// open an album, playlist, artist or category.
func (a *app) openRow(r RowItem) {
	if r.Kind == "song" && r.VideoID != "" {
		if r.ContextID != "" {
			a.playFromContext(r.ContextID, r.Index)
		} else {
			a.playSong(rowToSong(r))
		}
		return
	}
	if r.BrowseID != "" {
		a.navigate(route{Page: "browse", ID: r.BrowseID, Params: r.BrowseParams})
	}
}

func (a *app) submitSearch() {
	q := strings.TrimSpace(a.searchDraft.Peek())
	if q == "" {
		return
	}
	if a.route.Peek().Page != "search" {
		a.navigate(route{Page: "search"})
	}
	a.searchQuery.Set(q)
}

// ---- Play list contexts ----

func (a *app) registerList(songs []Song) string {
	if len(songs) == 0 {
		return ""
	}
	a.ctxMu.Lock()
	defer a.ctxMu.Unlock()
	a.ctxSeq++
	id := fmt.Sprintf("ctx%d", a.ctxSeq)
	a.contexts[id] = songs
	return id
}

func (a *app) context(id string) []Song {
	a.ctxMu.Lock()
	defer a.ctxMu.Unlock()
	return a.contexts[id]
}

// prepareRows gives rows unique keys and hooks the song rows up to a
// registered play list, so playing one plays the whole list as its queue.
func (a *app) prepareRows(prefix string, rows []RowItem) []RowItem {
	var songs []Song
	songIndex := map[int]int{}
	for i, r := range rows {
		if r.Kind == "song" && r.VideoID != "" {
			s := rowToSong(r)
			s.UID = r.VideoID
			s.Index = len(songs)
			songIndex[i] = s.Index
			songs = append(songs, s)
		}
	}
	ctxID := a.registerList(songs)
	for i := range rows {
		rows[i].UID = fmt.Sprintf("%s-%d", prefix, i)
		if idx, ok := songIndex[i]; ok {
			rows[i].ContextID = ctxID
			rows[i].Index = idx
		}
	}
	return rows
}

func (a *app) prepareShelf(prefix string, sh Shelf) Shelf {
	sh.UID = prefix
	sh.Items = a.prepareRows(prefix, sh.Items)
	return sh
}

// prepareBrowse gives a fetched browse page's songs and shelves their keys
// and contexts.
func (a *app) prepareBrowse(page BrowsePage) BrowsePage {
	if len(page.Songs) > 0 {
		ctxID := a.registerList(page.Songs)
		for i := range page.Songs {
			page.Songs[i].UID = fmt.Sprintf("%s-%d", ctxID, i)
			page.Songs[i].ContextID = ctxID
			page.Songs[i].Index = i
		}
	}
	for i := range page.Shelves {
		page.Shelves[i] = a.prepareShelf(fmt.Sprintf("bs%d", i), page.Shelves[i])
	}
	return page
}

func (a *app) prepareHome(page HomePage) HomePage {
	for i := range page.Shelves {
		page.Shelves[i] = a.prepareShelf(fmt.Sprintf("home%d", i), page.Shelves[i])
	}
	return page
}

// ---- Data fetching (called off the main thread) ----

func (a *app) fetchHome(ctx context.Context, params string) (HomePage, error) {
	page, err := a.svc.Home(ctx, params)
	if err != nil {
		return page, err
	}
	return a.prepareHome(page), nil
}

func (a *app) fetchExplore(ctx context.Context) (ExplorePage, error) {
	page, err := a.svc.Explore(ctx)
	if err != nil {
		return page, err
	}
	for i := range page.Shelves {
		page.Shelves[i] = a.prepareShelf(fmt.Sprintf("ex%d", i), page.Shelves[i])
	}
	return page, nil
}

func (a *app) fetchMoodsGenres(ctx context.Context) ([]NavGroup, error) {
	return a.svc.MoodsGenres(ctx)
}

func (a *app) fetchLibrary(ctx context.Context, kind string) ([]RowItem, error) {
	rows, err := a.svc.Library(ctx, kind)
	if err != nil {
		return nil, err
	}
	return a.prepareRows("lib"+kind, rows), nil
}

func (a *app) fetchSearch(ctx context.Context, query string) ([]RowItem, error) {
	rows, err := a.svc.Search(ctx, query)
	if err != nil {
		return nil, err
	}
	return a.prepareRows("s", rows), nil
}

func (a *app) fetchBrowse(ctx context.Context, id, params string) (BrowsePage, error) {
	page, err := a.svc.Browse(ctx, id, params)
	if err != nil {
		return page, err
	}
	return a.prepareBrowse(page), nil
}

// fetchLyrics asks YouTube Music and LrcLib at once and prefers the first
// synced answer, then YouTube Music's, then LrcLib's.
func (a *app) fetchLyrics(ctx context.Context, song Song) (Lyrics, error) {
	if song.VideoID == "" {
		return Lyrics{}, fmt.Errorf("belum ada lagu yang diputar")
	}
	type result struct {
		lyr Lyrics
		err error
	}
	lrcCh := make(chan result, 1)
	ytCh := make(chan result, 1)
	go func() {
		lyr, err := a.svc.LrcLib(ctx, song)
		lrcCh <- result{lyr, err}
	}()
	go func() {
		lyr, err := a.svc.YouTubeLyrics(ctx, song.VideoID)
		ytCh <- result{lyr, err}
	}()
	lrc := <-lrcCh
	yt := <-ytCh
	if lrc.err == nil && lrc.lyr.Synced && len(lrc.lyr.Lines) > 0 {
		return lrc.lyr, nil
	}
	if yt.err == nil && yt.lyr.Synced && len(yt.lyr.Lines) > 0 {
		return yt.lyr, nil
	}
	if lrc.err == nil && len(lrc.lyr.Lines) > 0 {
		return lrc.lyr, nil
	}
	if yt.err == nil && len(yt.lyr.Lines) > 0 {
		return yt.lyr, nil
	}
	return Lyrics{}, fmt.Errorf("lirik tidak tersedia untuk lagu ini")
}

// recordRecent puts a song at the front of the recently played list.
func (a *app) recordRecent(sc Song) {
	if sc.VideoID == "" {
		return
	}
	a.recent.Update(func(list []Song) []Song {
		entry := sc
		entry.UID = sc.VideoID
		entry.ContextID = ""
		entry.Index = 0
		out := make([]Song, 0, 21)
		out = append(out, entry)
		for _, x := range list {
			if x.VideoID == sc.VideoID {
				continue
			}
			out = append(out, x)
			if len(out) >= 20 {
				break
			}
		}
		return out
	})
	a.recordPlay(sc)
	a.persist()
}

// recordPlay counts a play for the stats page.
func (a *app) recordPlay(sc Song) {
	if sc.VideoID == "" {
		return
	}
	a.stats.Update(func(list []PlayStat) []PlayStat {
		out := append([]PlayStat(nil), list...)
		for i := range out {
			if out[i].VideoID == sc.VideoID {
				out[i].Count++
				out[i].Title = sc.Title
				out[i].Artists = sc.Artists
				if sc.Duration > 0 {
					out[i].Seconds = sc.Duration
				}
				return out
			}
		}
		out = append(out, PlayStat{VideoID: sc.VideoID, Title: sc.Title, Artists: sc.Artists, Count: 1, Seconds: sc.Duration})
		if len(out) > 500 {
			out = out[len(out)-500:]
		}
		return out
	})
}

// ---- Favorites ----

func (a *app) isFavorite(videoID string) bool {
	if videoID == "" {
		return false
	}
	for _, s := range a.favorites.Get() {
		if s.VideoID == videoID {
			return true
		}
	}
	return false
}

func (a *app) toggleFavorite(s Song) {
	if s.VideoID == "" {
		return
	}
	a.favorites.Update(func(list []Song) []Song {
		for i, x := range list {
			if x.VideoID == s.VideoID {
				out := make([]Song, 0, len(list)-1)
				out = append(out, list[:i]...)
				out = append(out, list[i+1:]...)
				return out
			}
		}
		added := s
		added.UID = s.VideoID
		added.ContextID = ""
		added.Index = 0
		return append(append([]Song(nil), list...), added)
	})
	a.persist()
}

// ---- Login ----

func (a *app) login() {
	cookie := strings.TrimSpace(a.cookieDraft.Peek())
	if cookie == "" {
		a.loginErr.Set("Tempel cookie YouTube Music dulu.")
		return
	}
	if a.loginBusy.Peek() {
		return
	}
	a.loginBusy.Set(true)
	a.loginErr.Set("")
	client := a.it
	if client == nil {
		client = NewInnerTube()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		probe := NewInnerTube()
		probe.SetCookie(cookie)
		info, err := probe.Account(ctx)
		a.post(func() {
			a.loginBusy.Set(false)
			if err != nil {
				a.loginErr.Set(err.Error())
				return
			}
			client.SetCookie(cookie)
			a.cookie.Set(cookie)
			a.loggedIn.Set(true)
			a.sessionExpired.Set(false)
			a.accountName.Set(info.Name)
			a.accountEmail.Set(info.Email)
			a.accountAvatar.Set(info.Thumbnail)
			a.cookieDraft.Set("")
			a.persist()
			a.authChanged()
		})
	}()
}

// authChanged makes every page load again for the current session.
func (a *app) authChanged() {
	a.authGen.Set(a.authGen.Peek() + 1)
}

func (a *app) logout() {
	if a.it != nil {
		a.it.SetCookie("")
	}
	a.cookie.Set("")
	a.loggedIn.Set(false)
	a.sessionExpired.Set(false)
	a.accountName.Set("")
	a.accountEmail.Set("")
	a.accountAvatar.Set("")
	a.loginErr.Set("")
	a.cancelBrowserLogin()
	a.persist()
	a.authChanged()
	go a.removeSignInProfile()
	// Sign the webview session out too, so the next Google login starts
	// fresh. Unit tests have no window and no webview session.
	if a.win != nil {
		go clearYouTubeCookies()
	}
	if r := a.route.Peek(); r.Page == "browse" && strings.HasPrefix(r.ID, "VLLM") {
		a.route.Set(route{Page: "home"})
	}
}

// refreshAccount checks the saved session and updates the account's name,
// email and picture from the account menu. When YouTube no longer takes
// the cookie, the session is renewed from the kept sign-in profile in the
// background; only when that fails too does the app say the session ended.
// A request that fails on the way (offline, a timeout) changes nothing.
func (a *app) refreshAccount() {
	client := a.it
	if client == nil || !client.HasAuth() || !a.sessionBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.sessionBusy.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		info, err := client.Account(ctx)
		cancel()
		if err != nil && errors.Is(err, errNotSignedIn) {
			rctx, rcancel := context.WithTimeout(context.Background(), 60*time.Second)
			cookie, rinfo, rerr := a.renewSession(rctx)
			rcancel()
			if rerr == nil {
				a.post(func() {
					if !a.loggedIn.Peek() {
						return // signed out meanwhile
					}
					client.SetCookie(cookie)
					a.cookie.Set(cookie)
					a.sessionExpired.Set(false)
					a.applyAccount(rinfo)
					a.authChanged()
				})
				return
			}
			// The saved cookie no longer signs in, so the pages fall back
			// to the public content: say so instead of hiding it.
			a.post(func() {
				if a.loggedIn.Peek() && client.HasAuth() {
					a.sessionExpired.Set(true)
				}
			})
			return
		}
		if err != nil {
			return
		}
		a.post(func() {
			a.sessionExpired.Set(false)
			a.applyAccount(info)
		})
	}()
}

// applyAccount shows and saves what the account menu says of the account.
func (a *app) applyAccount(info AccountInfo) {
	if info.Name != "" {
		a.accountName.Set(info.Name)
	}
	if info.Email != "" {
		a.accountEmail.Set(info.Email)
	}
	if info.Thumbnail != "" {
		a.accountAvatar.Set(info.Thumbnail)
	}
	a.persist()
}

// keepSession checks the session every half hour while the app runs, so
// it is renewed before the pages fall back to public content.
func (a *app) keepSession() {
	go func() {
		t := time.NewTicker(30 * time.Minute)
		defer t.Stop()
		for range t.C {
			a.post(a.refreshAccount)
		}
	}()
}

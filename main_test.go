package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fakeService is a musicService that answers from memory, so tests never
// touch the network.
type fakeService struct {
	home    HomePage
	explore ExplorePage
	moods   []NavGroup
	library []RowItem
	rows    []RowItem
	browse  BrowsePage
	songs   []Song
	lyrics  Lyrics
}

func (f *fakeService) Home(ctx context.Context, params string) (HomePage, error) {
	// A fresh page per call, as the network gives: callers edit it in place.
	page := f.home
	page.Shelves = slices.Clone(page.Shelves)
	return page, nil
}
func (f *fakeService) Explore(ctx context.Context) (ExplorePage, error)    { return f.explore, nil }
func (f *fakeService) MoodsGenres(ctx context.Context) ([]NavGroup, error) { return f.moods, nil }
func (f *fakeService) Library(ctx context.Context, kind string) ([]RowItem, error) {
	return f.library, nil
}
func (f *fakeService) Search(ctx context.Context, q string) ([]RowItem, error) {
	if f.rows == nil {
		return nil, nil
	}
	return f.rows, nil
}
func (f *fakeService) Browse(ctx context.Context, id, params string) (BrowsePage, error) {
	return f.browse, nil
}
func (f *fakeService) UpNext(ctx context.Context, videoID string, limit int) ([]Song, error) {
	return nil, nil
}
func (f *fakeService) Stream(ctx context.Context, videoID string) (StreamInfo, error) {
	return StreamInfo{}, nil
}
func (f *fakeService) YouTubeLyrics(ctx context.Context, videoID string) (Lyrics, error) {
	return f.lyrics, nil
}
func (f *fakeService) LrcLib(ctx context.Context, song Song) (Lyrics, error) {
	return Lyrics{}, nil
}
func (f *fakeService) Account(ctx context.Context) (AccountInfo, error) {
	return AccountInfo{Name: "Ridho", Email: "ridho@example.com"}, nil
}

// settle runs frames until the async fetches in flight have delivered
// their results.
func settle(tt *ui.Tester) {
	for i := 0; i < 2000; i++ {
		if tt.FrameRequested() {
			tt.Frame()
		} else {
			runtime.Gosched()
		}
	}
	tt.Frame()
}

func testApp(f *fakeService, saved settings) *app {
	st := loadStore("")
	saved.Volume = 0.8
	if saved.Repeat == "" {
		saved.Repeat = "off"
	}
	st.Save(saved)
	return newApp(f, st)
}

func TestHomeView(t *testing.T) {
	f := &fakeService{home: HomePage{Shelves: []Shelf{{
		Title: "Fake Shelf",
		Items: []RowItem{{Kind: "song", Title: "Fake Song", Subtitle: "Fake Artist", VideoID: "vid1", Duration: 200}},
	}}}}
	a := testApp(f, settings{})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)

	if !tt.HasText("New Releases") || !tt.HasText("New Feed") {
		t.Errorf("top bar missing, texts %q", tt.Texts())
	}
	if !tt.HasText("Fake Shelf") {
		t.Errorf("shelf title missing, texts %q", tt.Texts())
	}
	if !tt.HasText("Fake Song") {
		t.Errorf("shelf item missing, texts %q", tt.Texts())
	}
	if !tt.HasText("Belum ada lagu") {
		t.Errorf("player bar empty state missing, texts %q", tt.Texts())
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestSearchPageShowsResults(t *testing.T) {
	f := &fakeService{rows: []RowItem{
		{Kind: "song", Title: "Shape of You", Subtitle: "Ed Sheeran • Divide", VideoID: "JGwWNGJdvx8", Duration: 234},
		{Kind: "album", Title: "Divide", Subtitle: "Ed Sheeran", BrowseID: "MPREb_x"},
	}}
	a := testApp(f, settings{})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)

	if err := tt.Click("Buka pencarian"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Ketik judul lagu, album, atau artis, lalu tekan Enter.") {
		t.Errorf("search hint missing, texts %q", tt.Texts())
	}
	a.searchDraft.Set("shape of you")
	if err := tt.Click("Cari sekarang"); err != nil {
		t.Fatalf("click Cari sekarang: %v", err)
	}
	settle(tt)
	if !tt.HasText("Shape of You") {
		t.Errorf("search result missing, texts %q", tt.Texts())
	}
	if !tt.HasText("Album • Ed Sheeran") {
		t.Errorf("album row missing, texts %q", tt.Texts())
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestFavoritesAndQueuePanels(t *testing.T) {
	song := Song{VideoID: "vid1", Title: "Liked Song", Artists: "Singer", Duration: 100}
	f := &fakeService{}
	a := testApp(f, settings{Favorites: []Song{song}})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)

	if err := tt.Click("Lagu disukai"); err != nil {
		t.Fatalf("click favorites: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Liked Song") {
		t.Errorf("favorite row missing, texts %q", tt.Texts())
	}

	// The queue panel shows what was added to the queue.
	if err := tt.Click("Antrean"); err != nil {
		t.Fatalf("click Antrean: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Antrean kosong.") {
		t.Errorf("empty queue hint missing, texts %q", tt.Texts())
	}

	// Adding to a non-empty queue does not start playback (tests have no
	// audio output); the panel lists it.
	a.queue.Set([]QueueItem{{ID: 1, Song: song}})
	tt.Frame()
	if !tt.HasText("Liked Song") {
		t.Errorf("queue row missing, texts %q", tt.Texts())
	}
	if !tt.HasText("1 lagu di antrean") {
		t.Errorf("queue count missing, texts %q", tt.Texts())
	}
}

func TestSettingsPage(t *testing.T) {
	f := &fakeService{}
	a := testApp(f, settings{})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)

	if err := tt.Click("Buka pengaturan"); err != nil {
		t.Fatalf("click settings: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Akun YouTube Music") {
		t.Errorf("account section missing, texts %q", tt.Texts())
	}
	if !tt.HasText("Masuk dengan Google") {
		t.Errorf("Google login button missing, texts %q", tt.Texts())
	}
	if tt.HasText("Masuk dengan cookie") || tt.HasText("Login lewat window app (cadangan)") {
		t.Errorf("extra login doors still present, texts %q", tt.Texts())
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestToggleFavorite(t *testing.T) {
	f := &fakeService{}
	a := testApp(f, settings{})
	song := Song{VideoID: "abc", Title: "T", Artists: "A"}
	a.toggleFavorite(song)
	if !a.isFavorite("abc") || len(a.favorites.Peek()) != 1 {
		t.Fatalf("favorite not added: %v", a.favorites.Peek())
	}
	a.toggleFavorite(song)
	if a.isFavorite("abc") || len(a.favorites.Peek()) != 0 {
		t.Fatalf("favorite not removed: %v", a.favorites.Peek())
	}
}

func TestYouTubeLoginCookieChecks(t *testing.T) {
	full := "PREF=x; LOGIN_INFO=abc; SAPISID=sap; __Secure-3PSID=psid"
	if !hasCompleteLoginCookie(full) {
		t.Error("full cookie should be complete")
	}
	if hasCompleteLoginCookie("SAPISID=sap; __Secure-3PSID=psid") {
		t.Error("missing LOGIN_INFO should be incomplete")
	}
	if hasCompleteLoginCookie("LOGIN_INFO=abc; PREF=x") {
		t.Error("missing SAPISID family should be incomplete")
	}
	if !hasCompleteLoginCookie("LOGIN_INFO=abc; __Secure-3PAPISID=pap") {
		t.Error("__Secure-3PAPISID should count")
	}
	if _, ok := sapisidHash(full, "https://music.youtube.com"); !ok {
		t.Error("sapisidHash should find SAPISID")
	}
	if _, ok := sapisidHash("LOGIN_INFO=abc; __Secure-1PAPISID=pap", "https://music.youtube.com"); !ok {
		t.Error("sapisidHash should fall back to __Secure-1PAPISID")
	}
	if !isYouTubeHost("https://music.youtube.com/watch") || !isYouTubeHost("https://www.youtube.com/") {
		t.Error("youtube hosts should match")
	}
	if isYouTubeHost("https://accounts.google.com/ServiceLogin") || isYouTubeHost("https://notyoutube.com/") {
		t.Error("non-youtube hosts should not match")
	}
}

func TestBrowserCookieHeader(t *testing.T) {
	cookies := []any{
		map[string]any{"domain": ".youtube.com", "name": "LOGIN_INFO", "value": "abc"},
		map[string]any{"domain": ".youtube.com", "name": "SAPISID", "value": "sap"},
		map[string]any{"domain": "music.youtube.com", "name": "__Secure-3PSID", "value": "psid"},
		map[string]any{"domain": ".google.com", "name": "SID", "value": "google-session"},
	}
	header := cookieHeaderFromCDPCookies(cookies)
	if !strings.Contains(header, "LOGIN_INFO=abc") || !strings.Contains(header, "SAPISID=sap") || !strings.Contains(header, "__Secure-3PSID=psid") {
		t.Errorf("cookie header = %q", header)
	}
	if strings.Contains(header, "SID=google-session") {
		t.Errorf("google.com cookie leaked into header: %q", header)
	}
	if !hasCompleteLoginCookie(header) {
		t.Errorf("header should be a complete login: %q", header)
	}
}

func TestWaveBarsFrom(t *testing.T) {
	// A quiet verse, a loud chorus and silence at the end.
	windows := make([]float64, 400)
	for i := range windows {
		switch {
		case i >= 350:
			windows[i] = 0
		case i >= 200:
			windows[i] = 0.25
		default:
			windows[i] = 0.02
		}
	}
	got := waveBarsFrom(windows)
	if len(got) != waveBars {
		t.Fatalf("len = %d, want %d", len(got), waveBars)
	}
	for i, h := range got {
		if h < 0.099 || h > 1 {
			t.Errorf("bar %d height = %v, want 0.1..1", i, h)
		}
	}
	if got[waveBars/2] < 0.95 {
		t.Errorf("chorus bar = %v, want loudest height 1", got[waveBars/2])
	}
	if got[2] >= got[waveBars/2] {
		t.Errorf("quiet verse bar %v should be below chorus bar %v", got[2], got[waveBars/2])
	}
	if got[waveBars-1] > 0.11 {
		t.Errorf("silent ending bar = %v, want at the floor", got[waveBars-1])
	}

	a, b := fallbackWave("abcDEF"), fallbackWave("abcDEF")
	if len(a) != waveBars {
		t.Fatalf("fallback len = %d", len(a))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("fallback not deterministic at %d", i)
		}
	}
	other := fallbackWave("other")
	same := 0
	for i := range a {
		if a[i] == other[i] {
			same++
		}
	}
	if same > waveBars/2 {
		t.Errorf("fallback shapes for different songs are too alike (%d/%d equal)", same, waveBars)
	}
}

func mustMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("bad fixture: %v", err)
	}
	return out
}

func TestParseHomeChipsAndExplore(t *testing.T) {
	resp := mustMap(t, `{
		"contents": {"section": {"chips": [
			{"chipCloudChipRenderer": {"text": {"runs": [{"text": "Chill"}]},
				"navigationEndpoint": {"browseEndpoint": {"params": "p-chill"}}}},
			{"chipCloudChipRenderer": {"text": {"runs": [{"text": "Relax"}]},
				"navigationEndpoint": {"browseEndpoint": {"params": "p-relax"}}}}
		]}}
	}`)
	chips := parseHomeChips(resp)
	if len(chips) != 2 || chips[0].Title != "Chill" || chips[0].Params != "p-chill" || chips[1].Params != "p-relax" {
		t.Errorf("chips = %+v", chips)
	}

	explore := mustMap(t, `{
		"contents": {"section": {"contents": [
			{"musicNavigationButtonRenderer": {"buttonText": {"runs": [{"text": "Charts"}]},
				"clickCommand": {"browseEndpoint": {"browseId": "FEmusic_charts"}}}},
			{"musicNavigationButtonRenderer": {"buttonText": {"runs": [{"text": "Chill"}]},
				"clickCommand": {"browseEndpoint": {"browseId": "FEmusic_moods_and_genres_category", "params": "g1"}}}}
		]}}
	}`)
	nbs := parseNavButtons(explore)
	if len(nbs) != 2 || nbs[0].BrowseID != "FEmusic_charts" || nbs[1].Params != "g1" {
		t.Errorf("nav buttons = %+v", nbs)
	}

	groups := parseMoodsGenres(mustMap(t, `{
		"contents": {"section": {"contents": [
			{"gridRenderer": {"header": {"gridHeaderRenderer": {"title": {"runs": [{"text": "Moods & moments"}]}}},
				"items": [{"musicNavigationButtonRenderer": {"buttonText": {"runs": [{"text": "Chill"}]},
					"clickCommand": {"browseEndpoint": {"browseId": "FEmusic_moods_and_genres_category", "params": "g1"}}}}]}}
		]}}
	}`))
	if len(groups) != 1 || groups[0].Title != "Moods & moments" || len(groups[0].Buttons) != 1 || groups[0].Buttons[0].Title != "Chill" {
		t.Errorf("groups = %+v", groups)
	}
}

func TestParseLibraryRows(t *testing.T) {
	resp := mustMap(t, `{
		"contents": {"grid": {"items": [
			{"musicTwoRowItemRenderer": {
				"title": {"runs": [{"text": "My Playlist"}]},
				"subtitle": {"runs": [{"text": "Playlist"}]},
				"navigationEndpoint": {"browseEndpoint": {"browseId": "VL123", "browseEndpointContextSupportedConfigs": {"browseEndpointContextMusicConfig": {"pageType": "MUSIC_PAGE_TYPE_PLAYLIST"}}}},
				"thumbnailRenderer": {"musicThumbnailRenderer": {"thumbnail": {"thumbnails": [{"url": "http://x/1.jpg", "width": 300}]}}}
			}}
		]}}
	}`)
	rows := parseLibraryRows(resp)
	if len(rows) != 1 || rows[0].Title != "My Playlist" || rows[0].Kind != "playlist" || rows[0].BrowseID != "VL123" {
		t.Errorf("rows = %+v", rows)
	}
}

func TestHomeChipsAndSpeedDial(t *testing.T) {
	f := &fakeService{home: HomePage{
		Chips:   []Chip{{Title: "Chill", Params: "p1"}},
		Shelves: []Shelf{{Title: "Fake Shelf", Items: []RowItem{{Kind: "song", Title: "Fake Song", VideoID: "vid1", Duration: 200}}}},
	}}
	a := testApp(f, settings{})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	for _, want := range []string{"Semua", "Chill", "Explore", "Moods & genres", "Charts", "New releases", "Statistik", "Fake Song"} {
		if !tt.HasText(want) {
			t.Errorf("home missing %q, texts %q", want, tt.Texts())
		}
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestExploreAndMoodsPages(t *testing.T) {
	f := &fakeService{
		explore: ExplorePage{
			Moods: []NavButton{
				{Title: "New releases", BrowseID: "FEmusic_new_releases"},
				{Title: "Charts", BrowseID: "FEmusic_charts"},
				{Title: "Moods & genres", BrowseID: "FEmusic_moods_and_genres"},
				{Title: "Chill", BrowseID: "FEmusic_moods_and_genres_category", Params: "g1"},
			},
			Shelves: []Shelf{{Title: "Trending Now", Items: []RowItem{{Kind: "playlist", Title: "Mix One", BrowseID: "VL1"}}}},
		},
		moods: []NavGroup{{Title: "Genres", Buttons: []NavButton{{Title: "Pop", BrowseID: "FEmusic_moods_and_genres_category", Params: "g2"}}}},
	}
	a := testApp(f, settings{})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)

	if err := tt.Click("Explore"); err != nil {
		t.Fatalf("click Explore: %v", err)
	}
	settle(tt)
	for _, want := range []string{"New releases", "Charts", "Chill", "Trending Now", "Mix One"} {
		if !tt.HasText(want) {
			t.Errorf("explore missing %q, texts %q", want, tt.Texts())
		}
	}

	a.navigate(route{Page: "moods"})
	settle(tt)
	for _, want := range []string{"Genres", "Pop"} {
		if !tt.HasText(want) {
			t.Errorf("moods page missing %q, texts %q", want, tt.Texts())
		}
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestLibraryPage(t *testing.T) {
	f := &fakeService{library: []RowItem{
		{Kind: "playlist", Title: "Lib Playlist", Subtitle: "Playlist", BrowseID: "VL9"},
	}}
	a := testApp(f, settings{})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)

	a.navigate(route{Page: "library"})
	settle(tt)
	if !tt.HasText("Masuk dengan akun Google untuk melihat playlist, lagu, album, dan artis di library-mu.") {
		t.Errorf("logged-out library hint missing, texts %q", tt.Texts())
	}
	a.cookie.Set("SAPISID=x")
	a.loggedIn.Set(true)
	settle(tt)
	for _, want := range []string{"Playlists", "Lagu", "Album", "Artis", "Podcast", "Lib Playlist"} {
		if !tt.HasText(want) {
			t.Errorf("library missing %q, texts %q", want, tt.Texts())
		}
	}
}

func TestStatsPage(t *testing.T) {
	f := &fakeService{}
	a := testApp(f, settings{Stats: []PlayStat{
		{VideoID: "v1", Title: "Top Song", Artists: "Singer One, Singer Two", Count: 3, Seconds: 200},
		{VideoID: "v2", Title: "Second Song", Artists: "Singer One", Count: 1, Seconds: 180},
	}})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	a.navigate(route{Page: "stats"})
	settle(tt)
	for _, want := range []string{"Statistik", "Total putar", "4", "Lagu paling sering diputar", "Top Song", "3×", "Artis paling sering diputar", "Singer One", "Singer Two"} {
		if !tt.HasText(want) {
			t.Errorf("stats missing %q, texts %q", want, tt.Texts())
		}
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestSearchDiscovery(t *testing.T) {
	song := Song{VideoID: "fav1", Title: "Fav Song", Artists: "Fav Artist", Duration: 100}
	f := &fakeService{explore: ExplorePage{Shelves: []Shelf{{Title: "Explore Shelf", Items: []RowItem{{Kind: "playlist", Title: "Ex Card", BrowseID: "VL2"}}}}}}
	a := testApp(f, settings{Favorites: []Song{song}})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)

	if err := tt.Click("Buka pencarian"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	settle(tt)
	if !tt.HasText("Explore Shelf") || !tt.HasText("Saran") {
		t.Errorf("search discovery missing, texts %q", tt.Texts())
	}
	if err := tt.Click("Saran"); err != nil {
		t.Fatalf("click Saran: %v", err)
	}
	settle(tt)
	if !tt.HasText("Mungkin kamu suka") || !tt.HasText("Fav Song") {
		t.Errorf("search suggestions missing, texts %q", tt.Texts())
	}
}

func TestSearchFilterChips(t *testing.T) {
	f := &fakeService{rows: []RowItem{
		{Kind: "song", Title: "Only Song", Subtitle: "A", VideoID: "v1", Duration: 100},
		{Kind: "album", Title: "Only Album", Subtitle: "B", BrowseID: "MPREb_1"},
	}}
	a := testApp(f, settings{})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	if err := tt.Click("Buka pencarian"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	settle(tt)
	a.searchQuery.Set("x")
	settle(tt)
	if !tt.HasText("Only Song") || !tt.HasText("Only Album") {
		t.Fatalf("results missing, texts %q", tt.Texts())
	}
	if err := tt.Click("Album"); err != nil {
		t.Fatalf("click Album filter: %v", err)
	}
	settle(tt)
	if !tt.HasText("Only Album") || tt.HasText("Only Song") {
		t.Errorf("filter Album failed, texts %q", tt.Texts())
	}
}

func TestDominantColor(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 12, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 12; x++ {
			img.Set(x, y, color.RGBA{200, 60, 40, 255})
		}
	}
	got := dominantColor(img)
	if got[0] < 195 || got[0] > 205 || got[1] < 25 || got[1] > 45 || got[2] < 5 || got[2] > 20 {
		t.Errorf("dominantColor = %v, want a saturated version of [200 60 40]", got)
	}
	// Near-black artwork is lifted so white text still reads on it.
	dark := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			dark.Set(x, y, color.RGBA{20, 10, 30, 255})
		}
	}
	c := dominantColor(dark)
	if c[0] < 30 && c[1] < 30 && c[2] < 30 {
		t.Errorf("dark colour not lifted: %v", c)
	}
}

func TestScrollBarShowsOnlyWhileScrolling(t *testing.T) {
	f := &fakeService{home: HomePage{Shelves: []Shelf{
		{UID: "s1", Title: "Shelf", Items: []RowItem{
			{UID: "i1", Title: "One", Thumbnail: "http://x/1.jpg", Kind: "album", BrowseID: "MPREb1"},
			{UID: "i2", Title: "Two", Thumbnail: "http://x/2.jpg", Kind: "album", BrowseID: "MPREb2"},
			{UID: "i3", Title: "Three", Thumbnail: "http://x/3.jpg", Kind: "album", BrowseID: "MPREb3"},
			{UID: "i4", Title: "Four", Thumbnail: "http://x/4.jpg", Kind: "album", BrowseID: "MPREb4"},
			{UID: "i5", Title: "Five", Thumbnail: "http://x/5.jpg", Kind: "album", BrowseID: "MPREb5"},
			{UID: "i6", Title: "Six", Thumbnail: "http://x/6.jpg", Kind: "album", BrowseID: "MPREb6"},
			{UID: "i7", Title: "Seven", Thumbnail: "http://x/7.jpg", Kind: "album", BrowseID: "MPREb7"},
			{UID: "i8", Title: "Eight", Thumbnail: "http://x/8.jpg", Kind: "album", BrowseID: "MPREb8"},
		}},
		{UID: "s2", Title: "Shelf 2", Items: []RowItem{
			{UID: "i2", Title: "Two", Thumbnail: "http://x/2.jpg", Kind: "album", BrowseID: "MPREb2"},
		}},
		{UID: "s3", Title: "Shelf 3", Items: []RowItem{
			{UID: "i3", Title: "Three", Thumbnail: "http://x/3.jpg", Kind: "album", BrowseID: "MPREb3"},
		}},
		{UID: "s4", Title: "Shelf 4", Items: []RowItem{
			{UID: "i4", Title: "Four", Thumbnail: "http://x/4.jpg", Kind: "album", BrowseID: "MPREb4"},
		}},
	}}}
	a := testApp(f, settings{})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	sb := a.scrollBarFor("home")
	if sb.vis.Peek() {
		t.Fatalf("scroll bar visible before scrolling")
	}
	tt.Scroll(ui.Point{X: 400, Y: 400}, 0, 240)
	settle(tt)
	if !sb.vis.Peek() {
		t.Fatalf("scroll bar not shown while scrolling")
	}
	if sb.st.Y() == 0 || sb.st.MaxY() == 0 {
		t.Errorf("scroll state not tracked: y=%v maxY=%v", sb.st.Y(), sb.st.MaxY())
	}
	bar, ok := tt.Find("Bar gulir")
	if !ok || bar.W <= 0 || bar.H <= 0 {
		t.Errorf("scroll bar overlay not laid out: %+v ok=%v", bar, ok)
	}
	thumb, ok := tt.Find("Bar gulir thumb")
	if !ok || thumb.H < 28 || thumb.H > bar.H {
		t.Errorf("scroll bar thumb not sized: %+v (bar %+v) ok=%v", thumb, bar, ok)
	}
	if shelfBar := a.scrollBarFor("shelf:home0"); shelfBar.vis.Peek() {
		t.Errorf("horizontal shelf bar flashed by a vertical scroll")
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestRangeReaderSendsMediaHeaders(t *testing.T) {
	payload := make([]byte, 2048)
	for i := range payload {
		payload[i] = byte(i)
	}
	var bad atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("User-Agent") != "UA-1" || req.Header.Get("Origin") != "https://www.youtube.com" ||
			req.Header.Get("Referer") != "https://www.youtube.com/" || req.Header.Get("Accept-Encoding") != "identity" {
			bad.Add(1)
		}
		if req.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-0/%d", len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(payload[:1])
			return
		}
		// A refused URL is not retried: the player resolves a fresh one.
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	info := StreamInfo{URL: srv.URL, Size: int64(len(payload)), UserAgent: "UA-1", Origin: "https://www.youtube.com", Referer: "https://www.youtube.com/"}
	rr, err := newRangeReader(context.Background(), info)
	if err != nil {
		t.Fatalf("newRangeReader: %v", err)
	}
	defer rr.Close()
	start := time.Now()
	if _, err := io.ReadAll(rr); err == nil {
		t.Fatalf("read of a refused URL should fail")
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("refused chunk retried for %v; should fail at once", time.Since(start))
	}
	if bad.Load() > 0 {
		t.Errorf("media request missing headers on %d requests", bad.Load())
	}
}

func TestRangeReaderRetriesShortChunks(t *testing.T) {
	payload := make([]byte, 2*(1<<20)+123)
	for i := range payload {
		payload[i] = byte(i*7 + i/256)
	}
	var shortOnce atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-0/%d", len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(payload[:1])
			return
		}
		var from, to int
		fmt.Sscanf(req.Header.Get("Range"), "bytes=%d-%d", &from, &to)
		body := payload[from : to+1]
		// A throttled CDN that answers one range with only half its bytes:
		// the reader must retry, not hand the decoder a cut stream.
		if from == 1<<20 && shortOnce.Add(1) == 1 {
			body = body[:len(body)/2]
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, from+len(body)-1, len(payload)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(body)
	}))
	defer srv.Close()
	rr, err := newRangeReader(context.Background(), StreamInfo{URL: srv.URL, Size: int64(len(payload))})
	if err != nil {
		t.Fatalf("newRangeReader: %v", err)
	}
	defer rr.Close()
	got, err := io.ReadAll(rr)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("read %d bytes, want %d (stream cut short)", len(got), len(payload))
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("payload mismatch")
	}
}

func TestRangeReaderServerIgnoringRange(t *testing.T) {
	payload := make([]byte, 2*(1<<20)+55)
	for i := range payload {
		payload[i] = byte(i*3 + i/512)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-0/%d", len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(payload[:1])
			return
		}
		// Ignores Range entirely and sends the whole file.
		w.WriteHeader(http.StatusOK)
		w.Write(payload)
	}))
	defer srv.Close()
	rr, err := newRangeReader(context.Background(), StreamInfo{URL: srv.URL, Size: int64(len(payload))})
	if err != nil {
		t.Fatalf("newRangeReader: %v", err)
	}
	defer rr.Close()
	got, err := io.ReadAll(rr)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch (%d bytes read of %d)", len(got), len(payload))
	}
}

func TestMarqueeScrollsLongTitle(t *testing.T) {
	f := &fakeService{}
	a := testApp(f, settings{})
	title := "This Is A Very Long Song Title That Cannot Fit In The Pill"
	a.current.Set(Song{VideoID: "vid1", Title: title, Artists: "A Very Long Artist Name Too", Duration: 200})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	r1, ok := tt.Find(title)
	if !ok {
		t.Fatalf("title not found, texts %q", tt.Texts())
	}
	for i := 0; i < 300; i++ {
		tt.Frame()
	}
	r2, _ := tt.Find(title)
	// The marquee alternates left and right continuously; after settle()
	// it may already be on either leg.
	if math.Abs(float64(r2.X-r1.X)) <= 1 {
		t.Errorf("long title did not glide: x %v -> %v", r1.X, r2.X)
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestPlayerBarShowsOnceSongChosen(t *testing.T) {
	f := &fakeService{}
	a := testApp(f, settings{})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	if tt.HasText("0:00") {
		t.Errorf("player bar visible with nothing playing, texts %q", tt.Texts())
	}
	a.current.Set(Song{VideoID: "vid1", Title: "Test Song", Artists: "Test Singer", Duration: 200})
	settle(tt)
	if !tt.HasText("0:00") {
		t.Errorf("player bar missing after choosing a song, texts %q", tt.Texts())
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestLyricsSplash(t *testing.T) {
	f := &fakeService{lyrics: Lyrics{
		Synced: true,
		Source: "Test",
		Lines:  []LyricLine{{Index: 0, TimeMs: 0, Text: "Hello lyric"}},
	}}
	a := testApp(f, settings{})
	a.current.Set(Song{VideoID: "vid1", Title: "Test Song", Artists: "Test Singer"})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	if tt.HasText("Hello lyric") {
		t.Fatalf("lyrics splash visible before opening")
	}
	a.splashOpen()
	settle(tt)
	for _, want := range []string{"Test Song", "Test Singer", "Hello lyric", "Lirik • Test"} {
		if !tt.HasText(want) {
			t.Errorf("splash missing %q, texts %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Tutup lirik"); err != nil {
		t.Fatalf("click Tutup lirik: %v", err)
	}
	settle(tt)
	if tt.HasText("Hello lyric") {
		t.Errorf("splash still open after closing, texts %q", tt.Texts())
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}
}

func TestRemoveCurrentQueueItemUpdatesSong(t *testing.T) {
	f := &fakeService{}
	a := testApp(f, settings{})
	s1 := Song{VideoID: "v1", Title: "Song One", Artists: "A1"}
	s2 := Song{VideoID: "v2", Title: "Song Two", Artists: "A2"}
	a.queue.Set([]QueueItem{{ID: 1, Song: s1}, {ID: 2, Song: s2}})
	a.queueIndex.Set(0)
	a.current.Set(s1)

	a.removeQueueItem(1)
	if a.current.Peek().VideoID != "v2" {
		t.Fatalf("current song after removing playing item = %q, want v2", a.current.Peek().VideoID)
	}
	if a.queueIndex.Peek() != 0 {
		t.Fatalf("queueIndex = %d, want 0", a.queueIndex.Peek())
	}
	a.stopPlayback()
}

func TestEnqueueUpdatesCurrentAndQueue(t *testing.T) {
	f := &fakeService{}
	a := testApp(f, settings{})
	s1 := Song{VideoID: "v1", Title: "First", Artists: "A1"}
	s2 := Song{VideoID: "v2", Title: "Second", Artists: "A2"}
	a.enqueue(s1)
	if len(a.queue.Peek()) != 1 || a.current.Peek().VideoID != "v1" || a.queueIndex.Peek() != 0 {
		t.Fatalf("after first enqueue: q=%d cur=%q idx=%d", len(a.queue.Peek()), a.current.Peek().VideoID, a.queueIndex.Peek())
	}
	a.enqueue(s2)
	if len(a.queue.Peek()) != 2 || a.current.Peek().VideoID != "v1" {
		t.Fatalf("after second enqueue: q=%d cur=%q", len(a.queue.Peek()), a.current.Peek().VideoID)
	}
	a.stopPlayback()
}

func TestRangeReaderCloseCancelsInflight(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", "bytes 0-0/2048")
			w.WriteHeader(http.StatusPartialContent)
			w.Write([]byte{1})
			return
		}
		select {
		case <-started:
		default:
			close(started)
		}
		<-req.Context().Done()
	}))
	defer srv.Close()
	rr, err := newRangeReader(context.Background(), StreamInfo{URL: srv.URL, Size: 2048})
	if err != nil {
		t.Fatalf("newRangeReader: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := rr.Read(make([]byte, 1024))
		done <- err
	}()
	<-started
	rr.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("expected read error after Close")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("Read did not abort after Close")
	}
}

func TestSplashActiveLyricLargerThanInactive(t *testing.T) {
	f := &fakeService{lyrics: Lyrics{
		Synced: true,
		Source: "Test",
		Lines: []LyricLine{
			{Index: 0, TimeMs: 0, Text: "Line active"},
			{Index: 1, TimeMs: 10000, Text: "Line inactive"},
		},
	}}
	a := testApp(f, settings{})
	a.current.Set(Song{VideoID: "vid1", Title: "Test Song", Artists: "Test Singer", Duration: 120})
	a.position.Set(1.0)
	a.splashOpen()
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	rActive, ok1 := tt.Find("Line active")
	rInactive, ok2 := tt.Find("Line inactive")
	if !ok1 || !ok2 {
		t.Fatalf("missing lyric lines ok1=%v ok2=%v texts=%q", ok1, ok2, tt.Texts())
	}
	if !(rActive.H > rInactive.H) {
		t.Errorf("active lyric height %v should be larger than inactive %v", rActive.H, rInactive.H)
	}
}

func TestSessionReachedMusic(t *testing.T) {
	stored := func(u string) []byte {
		b := make([]byte, 4, 4+len(u))
		binary.LittleEndian.PutUint32(b, uint32(len(u)))
		return append(b, u...)
	}
	signin := stored("https://accounts.google.com/v3/signin/identifier?continue=https://music.youtube.com/&service=youtube")
	if sessionReachedMusic(append([]byte("SNSS\x03\x00"), signin...)) {
		t.Fatal("URL inside ?continue= must not count as reaching YouTube Music")
	}
	done := append(append([]byte("SNSS"), signin...), stored("https://music.youtube.com/")...)
	if !sessionReachedMusic(done) {
		t.Fatal("stored music.youtube.com navigation not detected")
	}
	dir := t.TempDir()
	sess := filepath.Join(dir, "Default", "Sessions")
	if err := os.MkdirAll(sess, 0o755); err != nil {
		t.Fatal(err)
	}
	if signInFinished(dir) {
		t.Fatal("empty profile reported finished")
	}
	if err := os.WriteFile(filepath.Join(sess, "Session_1"), done, 0o600); err != nil {
		t.Fatal(err)
	}
	if !signInFinished(dir) {
		t.Fatal("profile with music.youtube.com session not detected")
	}
}

// Signing in again while the app already counts as signed in (an expired
// session) must still reload the pages with the new session.
func TestReloginRefetchesHome(t *testing.T) {
	f := &fakeService{home: HomePage{Shelves: []Shelf{{Title: "Shelf Lama"}}}}
	a := testApp(f, settings{Cookie: "LOGIN_INFO=old; SAPISID=old", AccountName: "Ridho"})
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	if !a.loggedIn.Peek() || !tt.HasText("Shelf Lama") {
		t.Fatalf("setup: loggedIn=%v texts=%q", a.loggedIn.Peek(), tt.Texts())
	}

	f.home = HomePage{Shelves: []Shelf{{Title: "Shelf Baru"}}}
	a.finishBrowserLogin("LOGIN_INFO=new; SAPISID=new", AccountInfo{Name: "Ridho"})
	settle(tt)
	if !tt.HasText("Shelf Baru") || tt.HasText("Shelf Lama") {
		t.Errorf("home not refetched after re-login, texts %q", tt.Texts())
	}

	f.home = HomePage{Shelves: []Shelf{{Title: "Shelf Publik"}}}
	a.logout()
	settle(tt)
	if !tt.HasText("Shelf Publik") {
		t.Errorf("home not refetched after logout, texts %q", tt.Texts())
	}
}

// rangeServer serves payload by byte range; refuse reports whether a range
// request for path should get 403.
func rangeServer(payload []byte, hits *sync.Map, refuse func(path string, from int) bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var from, to int
		fmt.Sscanf(req.Header.Get("Range"), "bytes=%d-%d", &from, &to)
		if req.Header.Get("Range") != "bytes=0-0" {
			if refuse(req.URL.Path, from) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if hits != nil {
				n, _ := hits.LoadOrStore(from, new(atomic.Int32))
				n.(*atomic.Int32).Add(1)
			}
		}
		to = min(to, len(payload)-1)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, len(payload)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(payload[from : to+1])
	}))
}

// A stream URL refused partway through the song is renewed and the bytes
// come in whole: the song holds for a moment instead of ending.
func TestMediaSourceRenewsRefusedURL(t *testing.T) {
	payload := make([]byte, 3*(1<<20)+77)
	for i := range payload {
		payload[i] = byte(i*5 + i/300)
	}
	srv := rangeServer(payload, nil, func(path string, from int) bool {
		return path == "/old" && from >= 1<<20
	})
	defer srv.Close()
	m, err := openMediaSource(context.Background(), "vid", StreamInfo{URL: srv.URL + "/old", Itag: 140})
	if err != nil {
		t.Fatalf("openMediaSource: %v", err)
	}
	var renewed atomic.Int32
	m.renew = func(context.Context) (StreamInfo, error) {
		renewed.Add(1)
		return StreamInfo{URL: srv.URL + "/new", Itag: 140, Size: int64(len(payload))}, nil
	}
	rr := m.newReader()
	defer rr.Close()
	m.startDownload()
	got, err := io.ReadAll(rr)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch: %d bytes of %d", len(got), len(payload))
	}
	if renewed.Load() == 0 {
		t.Errorf("refused URL was never renewed")
	}
	if !m.complete() {
		t.Errorf("source not complete after the whole read")
	}
}

// The player, the waveform and the background download share one source:
// every chunk is asked of the server once.
func TestMediaSourceFetchesEachChunkOnce(t *testing.T) {
	payload := make([]byte, 4*(1<<20)+9)
	for i := range payload {
		payload[i] = byte(i ^ i>>9)
	}
	var hits sync.Map
	srv := rangeServer(payload, &hits, func(string, int) bool { return false })
	defer srv.Close()
	m, err := openMediaSource(context.Background(), "vid", StreamInfo{URL: srv.URL})
	if err != nil {
		t.Fatalf("openMediaSource: %v", err)
	}
	m.hold()
	defer m.release()
	m.startDownload()
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rr := m.newReader()
			defer rr.Close()
			got, err := io.ReadAll(rr)
			if err != nil || !bytes.Equal(got, payload) {
				t.Errorf("reader %d: err=%v len=%d", i, err, len(got))
			}
		}()
	}
	wg.Wait()
	chunks := 0
	hits.Range(func(k, v any) bool {
		chunks++
		if n := v.(*atomic.Int32).Load(); n != 1 {
			t.Errorf("range from %v fetched %d times", k, n)
		}
		return true
	})
	if chunks != 5 {
		t.Errorf("fetched %d distinct chunks, want 5", chunks)
	}
}

// parseQueueSongs keeps the radio YouTube Music returns: one song per
// queueData, skipping the seed and repeats.
func TestParseQueueSongs(t *testing.T) {
	raw := `{"queueDatas":[
		{"content":{"playlistPanelVideoRenderer":{"videoId":"r1","title":{"runs":[{"text":"First Rec"}]},"shortBylineText":{"runs":[{"text":"Artist One"}]},"lengthText":{"runs":[{"text":"3:24"}]}}}},
		{"content":{"playlistPanelVideoRenderer":{"videoId":"seed","title":{"runs":[{"text":"Seed Song"}]}}}},
		{"content":{"playlistPanelVideoRenderer":{"videoId":"r1","title":{"runs":[{"text":"First Rec Again"}]}}}},
		{"content":{"playlistPanelVideoRenderer":{"videoId":"r2","title":{"runs":[{"text":"Second Rec"}]},"longBylineText":{"runs":[{"text":"Artist Two • 1.8B views • 19M likes"}]},"lengthText":{"runs":[{"text":"4:05"}]}}}},
		{"content":{"automixPreviewVideoRenderer":{}}}
	]}`
	var resp map[string]any
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatal(err)
	}
	songs := parseQueueSongs(resp, "seed", 10)
	if len(songs) != 2 {
		t.Fatalf("got %d songs, want 2: %+v", len(songs), songs)
	}
	if songs[0].VideoID != "r1" || songs[0].Title != "First Rec" || songs[0].Artists != "Artist One" || songs[0].Duration != 204 {
		t.Errorf("first song = %+v", songs[0])
	}
	if songs[1].VideoID != "r2" || songs[1].Artists != "Artist Two" || songs[1].Duration != 245 {
		t.Errorf("second song = %+v", songs[1])
	}
	if songs[0].Thumbnail == "" {
		t.Error("radio song has no cover")
	}
	if limited := parseQueueSongs(resp, "seed", 1); len(limited) != 1 {
		t.Errorf("limit 1 gave %d songs", len(limited))
	}
}

// Shuffle stays within the songs the user chose; the radio the app added
// after them plays in its own order.
func TestShuffleSkipsRadioSongs(t *testing.T) {
	a := testApp(&fakeService{}, settings{})
	q := []QueueItem{
		{ID: 1, Song: Song{VideoID: "a"}},
		{ID: 2, Song: Song{VideoID: "b"}},
		{ID: 3, Song: Song{VideoID: "r1"}, Auto: true},
		{ID: 4, Song: Song{VideoID: "r2"}, Auto: true},
	}
	seen := map[int]bool{}
	for i := 0; i < 100; i++ {
		n, ok := a.shufflePick(q, 0)
		if !ok {
			t.Fatal("no pick though another queued song is there")
		}
		if q[n].Auto {
			t.Fatalf("shuffle picked radio song %q", q[n].Song.VideoID)
		}
		seen[n] = true
	}
	if !seen[1] {
		t.Error("shuffle never picked the other queued song")
	}
	if _, ok := a.shufflePick(q, 2); ok {
		t.Error("shuffle picked a queued song while a radio song plays")
	}
	if _, ok := a.shufflePick(q[:1], 0); ok {
		t.Error("shuffle picked the only queued song")
	}
}

// An album page keeps its artist in the header's strapline and its tracks
// leave the artist out: both are filled in, so the album shows and plays
// with the right artist. A playlist keeps its own subtitle.
func TestParseBrowseAlbumArtist(t *testing.T) {
	raw := `{
		"header": {"musicResponsiveHeaderRenderer": {
			"title": {"runs": [{"text": "Whenever You Need Somebody"}]},
			"subtitle": {"runs": [{"text": "Album"}, {"text": " • "}, {"text": "1987"}]},
			"straplineTextOne": {"runs": [{"text": "Rick Astley", "navigationEndpoint": {"browseEndpoint": {"browseId": "UC1"}}}]},
			"thumbnail": {"musicThumbnailRenderer": {"thumbnail": {"thumbnails": [{"url": "https://img/cover.jpg", "width": 640, "height": 640}]}}}
		}},
		"contents": {"musicShelfRenderer": {"contents": [
			{"musicResponsiveListItemRenderer": {
				"flexColumns": [
					{"musicResponsiveListItemFlexColumnRenderer": {"text": {"runs": [{"text": "Never Gonna Give You Up", "navigationEndpoint": {"watchEndpoint": {"videoId": "dQw4w9WgXcQ"}}}]}}},
					{"musicResponsiveListItemFlexColumnRenderer": {"text": {}}}
				],
				"fixedColumns": [{"musicResponsiveListItemFixedColumnRenderer": {"text": {"runs": [{"text": "3:34"}]}}}]
			}}
		]}}
	}`
	var resp map[string]any
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatal(err)
	}
	page, err := parseBrowseResponse(resp)
	if err != nil {
		t.Fatal(err)
	}
	if page.Subtitle != "Album • Rick Astley • 1987" {
		t.Errorf("album subtitle = %q", page.Subtitle)
	}
	if len(page.Songs) != 1 {
		t.Fatalf("album songs = %d, want 1", len(page.Songs))
	}
	if s := page.Songs[0]; s.Title != "Never Gonna Give You Up" || s.VideoID != "dQw4w9WgXcQ" || s.Artists != "Rick Astley" || s.Duration != 214 {
		t.Errorf("album song = %+v", s)
	}

	playlist := `{
		"header": {"musicResponsiveHeaderRenderer": {
			"title": {"runs": [{"text": "Some Playlist"}]},
			"subtitle": {"runs": [{"text": "Playlist"}]},
			"straplineTextOne": {"runs": [{"text": "An Owner"}]}
		}},
		"contents": {"musicShelfRenderer": {"contents": [
			{"musicResponsiveListItemRenderer": {
				"flexColumns": [
					{"musicResponsiveListItemFlexColumnRenderer": {"text": {"runs": [{"text": "Track", "navigationEndpoint": {"watchEndpoint": {"videoId": "v9"}}}]}}},
					{"musicResponsiveListItemFlexColumnRenderer": {"text": {}}}
				]
			}}
		]}}
	}`
	var pl map[string]any
	if err := json.Unmarshal([]byte(playlist), &pl); err != nil {
		t.Fatal(err)
	}
	plPage, err := parseBrowseResponse(pl)
	if err != nil {
		t.Fatal(err)
	}
	if plPage.Subtitle != "Playlist" {
		t.Errorf("playlist subtitle = %q", plPage.Subtitle)
	}
	if len(plPage.Songs) != 1 || plPage.Songs[0].Artists != "" {
		t.Errorf("playlist songs = %+v", plPage.Songs)
	}
}

// YouTube Music's radio waits behind the songs the user chose, joins them
// when the queue runs low, and skips the songs already queued.
func TestRadioFillsUpNextInBatches(t *testing.T) {
	radio := make([]Song, 30)
	for i := range radio {
		radio[i] = Song{VideoID: fmt.Sprintf("r%d", i), Title: fmt.Sprintf("Rec %d", i), Artists: "Radio Artist"}
	}
	a := testApp(&fakeService{}, settings{})
	album := make([]Song, 10)
	items := make([]QueueItem, len(album))
	for i := range album {
		album[i] = Song{VideoID: fmt.Sprintf("a%d", i), Title: fmt.Sprintf("Album %d", i), Artists: "Album Artist"}
		items[i] = QueueItem{ID: int(a.nextQueueID.Add(1)), Song: album[i]}
	}
	a.queue.Set(items)
	a.queueIndex.Set(0)

	// A radio answer for a queue already replaced is dropped.
	stale := a.queueGen.Load()
	a.queueGen.Add(1)
	a.radioArrived(stale, []Song{{VideoID: "old1", Title: "Old Rec"}})
	if q := a.queue.Peek(); len(q) != len(album) {
		t.Fatalf("stale radio landed in the queue: %d items", len(q))
	}

	// The album's own songs stay in Up next: the radio waits until the
	// queue runs low, skipping songs the album already has.
	gen := a.queueGen.Add(1)
	a.radioArrived(gen, append([]Song{{VideoID: "a9", Title: "Album 9 Again"}}, radio...))
	if q := a.queue.Peek(); len(q) != len(album) {
		t.Fatalf("radio joined a full album's queue early: %d items", len(q))
	}
	a.queueIndex.Set(len(album) - 4)
	a.ensureRadioAhead()
	q := a.queue.Peek()
	if len(q) != len(album)+radioBatch-1 {
		t.Fatalf("queue has %d items, want %d", len(q), len(album)+radioBatch-1)
	}
	for i := range album {
		if q[i].Auto || q[i].Song.VideoID != fmt.Sprintf("a%d", i) {
			t.Fatalf("queue[%d] = %+v, want the album song", i, q[i])
		}
	}
	for i := len(album); i < len(q); i++ {
		if want := fmt.Sprintf("r%d", i-len(album)); q[i].Song.VideoID != want {
			t.Fatalf("queue[%d] = %q, want %q", i, q[i].Song.VideoID, want)
		}
		if !q[i].Auto {
			t.Errorf("radio song %q is not marked as radio", q[i].Song.VideoID)
		}
		if want := i == len(album); q[i].AutoStart != want {
			t.Errorf("queue[%d].AutoStart = %v, want %v", i, q[i].AutoStart, want)
		}
	}

	// The panel shows the radio under an Autoplay label.
	tt := ui.NewTester(a.view, 1280, 820)
	settle(tt)
	if err := tt.Click("Antrean"); err != nil {
		t.Fatalf("click Antrean: %v", err)
	}
	settle(tt)
	for _, want := range []string{"Autoplay", "Rekomendasi YouTube Music", "Rec 0"} {
		if !tt.HasText(want) {
			t.Errorf("queue panel missing %q, texts %q", want, tt.Texts())
		}
	}
	if errs := tt.Untracked(); len(errs) > 0 {
		t.Errorf("untracked signal reads at %v", errs)
	}

	// Playing near the end of the batch tops the queue up with the rest.
	a.queueIndex.Set(len(q) - 4)
	a.ensureRadioAhead()
	q = a.queue.Peek()
	if len(q) != len(album)+len(radio) {
		t.Fatalf("queue has %d items after the top up, want %d", len(q), len(album)+len(radio))
	}
	if last := q[len(q)-1].Song.VideoID; last != "r29" {
		t.Errorf("last queue song = %q, want r29", last)
	}

	// A lone song has nothing queued after it, so its radio joins at once.
	lone := Song{VideoID: "lone", Title: "Lone Song", Artists: "Singer"}
	a2 := testApp(&fakeService{}, settings{})
	a2.queue.Set([]QueueItem{{ID: 1, Song: lone}})
	a2.queueIndex.Set(0)
	a2.radioArrived(a2.queueGen.Add(1), []Song{{VideoID: "r0", Title: "Rec 0"}})
	if q := a2.queue.Peek(); len(q) != 2 || !q[1].Auto {
		t.Fatalf("lone song queue = %+v, want its radio after it", q)
	}

	// Radio that arrives while plenty of songs remain waits its turn.
	more := make([]Song, radioBatch+5)
	for i := range more {
		more[i] = Song{VideoID: fmt.Sprintf("x%d", i), Title: fmt.Sprintf("More %d", i)}
	}
	a.radioArrived(gen, more)
	a.radioMu.Lock()
	pending := len(a.radioPending)
	a.radioMu.Unlock()
	if pending != len(more) {
		t.Fatalf("pending radio = %d, want %d", pending, len(more))
	}
	if len(a.queue.Peek()) != len(album)+len(radio) {
		t.Fatalf("radio joined the queue early: %d items", len(a.queue.Peek()))
	}

	// Clearing the queue drops the radio songs still waiting to join it.
	a.clearQueue()
	if len(a.queue.Peek()) != 0 {
		t.Fatalf("queue not cleared: %d items", len(a.queue.Peek()))
	}
	a.radioMu.Lock()
	left := len(a.radioPending)
	a.radioMu.Unlock()
	if left != 0 {
		t.Fatalf("radio left after clearing the queue: %d songs", left)
	}
	a.queueIndex.Set(0)
	a.ensureRadioAhead()
	if len(a.queue.Peek()) != 0 {
		t.Fatalf("radio landed in the cleared queue: %+v", a.queue.Peek())
	}
}

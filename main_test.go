package main

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// fakeService is a musicService that answers from memory, so tests never
// touch the network.
type fakeService struct {
	home   HomePage
	rows   []RowItem
	browse BrowsePage
	songs  []Song
	lyrics Lyrics
}

func (f *fakeService) Home(ctx context.Context) (HomePage, error) { return f.home, nil }
func (f *fakeService) Search(ctx context.Context, q string) ([]RowItem, error) {
	if f.rows == nil {
		return nil, nil
	}
	return f.rows, nil
}
func (f *fakeService) Browse(ctx context.Context, id, params string) (BrowsePage, error) {
	return f.browse, nil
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
	if !tt.HasText("Masuk dengan cookie") {
		t.Errorf("manual login button missing, texts %q", tt.Texts())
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

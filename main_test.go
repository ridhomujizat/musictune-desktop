package main

import (
	"context"
	"math"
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

	if !tt.HasText("Musictune") || !tt.HasText("New Feed") {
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

	if err := tt.Click("Cari"); err != nil {
		t.Fatalf("click Cari: %v", err)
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

	if err := tt.Click("Favorite Songs"); err != nil {
		t.Fatalf("click Favorite Songs: %v", err)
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

	if err := tt.Click("My Account"); err != nil {
		t.Fatalf("click My Account: %v", err)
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

func TestSpectrumAnalyzer(t *testing.T) {
	an := newAnalyzer(44100)
	tone := func(freq float64) []float32 {
		out := make([]float32, 4096)
		for i := range out {
			out[i] = float32(0.5 * math.Sin(2*math.Pi*freq*float64(i)/44100))
		}
		return out
	}
	// Warm the analyzer up with a 1 kHz tone: the band covering 1 kHz
	// should stand well above the quiet ones.
	for i := 0; i < 4; i++ {
		an.Write(tone(1000))
		an.Bars()
	}
	bars := an.Bars()
	if len(bars) != spectrumBars {
		t.Fatalf("len = %d, want %d", len(bars), spectrumBars)
	}
	peak := 0
	for i, v := range bars {
		if v > bars[peak] {
			peak = i
		}
	}
	if peak < 7 || peak > 10 {
		t.Errorf("1 kHz peaked at band %d (%v), want around band 8-9", peak, bars)
	}
	if bars[peak] < 0.5 {
		t.Errorf("1 kHz peak level = %v, want at least 0.5", bars[peak])
	}
	quiet := bars[0]
	if quiet > bars[peak]-0.15 {
		t.Errorf("low band %v should be below the 1 kHz band %v", quiet, bars[peak])
	}

	// Silence decays the bars rather than snapping them.
	before := bars[peak]
	silent := an.Silence()
	if silent[peak] >= before {
		t.Errorf("silence did not decay: %v -> %v", before, silent[peak])
	}
	for i := 0; i < 40; i++ {
		silent = an.Silence()
	}
	if silent[peak] > 0.01 {
		t.Errorf("bars should settle to zero, got %v", silent[peak])
	}

	// Reset forgets the history so a seek starts from a clean window.
	an.Reset()
	if got := an.Bars(); got[peak] != 0 {
		t.Errorf("after reset bars = %v, want zero", got)
	}
}

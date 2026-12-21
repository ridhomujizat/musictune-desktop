package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
)

// TestLiveYouTubeMusic hits the real YouTube Music API. Run with:
//
//	ARCHIVETUNE_LIVE=1 go test -run TestLiveYouTubeMusic -v -timeout 180s
func TestLiveYouTubeMusic(t *testing.T) {
	if os.Getenv("ARCHIVETUNE_LIVE") == "" {
		t.Skip("set ARCHIVETUNE_LIVE=1 to run against YouTube Music")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	it := NewInnerTube()

	home, err := it.Home(ctx, "")
	if err != nil {
		t.Fatalf("Home: %v", err)
	}
	t.Logf("home: %d shelves", len(home.Shelves))
	if len(home.Shelves) == 0 {
		t.Fatal("home returned no shelves")
	}
	for i, sh := range home.Shelves {
		if i >= 3 {
			break
		}
		t.Logf("  shelf %q: %d items, first: %s (%s)", sh.Title, len(sh.Items), sh.Items[0].Title, sh.Items[0].Kind)
	}

	rows, err := it.Search(ctx, "shape of you")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	t.Logf("search: %d rows", len(rows))
	if len(rows) == 0 {
		t.Fatal("search returned no rows")
	}
	var songRow *RowItem
	var albumRow *RowItem
	for i := range rows {
		r := &rows[i]
		t.Logf("  %s | %s | %s | vid=%s browse=%s dur=%d", r.Kind, r.Title, r.Subtitle, r.VideoID, r.BrowseID, r.Duration)
		if r.Kind == "song" && songRow == nil {
			songRow = r
		}
		if r.Kind == "album" && albumRow == nil {
			albumRow = r
		}
	}
	if songRow == nil {
		t.Fatal("no song in search results")
	}

	if albumRow != nil {
		page, err := it.Browse(ctx, albumRow.BrowseID, albumRow.BrowseParams)
		if err != nil {
			t.Fatalf("Browse album: %v", err)
		}
		t.Logf("album %q: %d songs, %d shelves", page.Title, len(page.Songs), len(page.Shelves))
		if len(page.Songs) == 0 {
			t.Error("album page has no songs")
		}
	}

	info, err := it.Stream(ctx, songRow.VideoID)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	t.Logf("stream: itag=%d mime=%s bitrate=%d size=%d", info.Itag, info.MimeType, info.Bitrate, info.Size)
	rr, err := newRangeReader(ctx, info)
	if err != nil {
		t.Fatalf("range reader: %v", err)
	}
	defer rr.Close()
	pl, err := audio.OpenStream(rr)
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	t.Logf("audio: duration=%s", pl.Duration())
	if pl.Duration() < time.Minute {
		t.Errorf("unexpected short duration %s", pl.Duration())
	}
	pl.Close()

	song := rowToSong(*songRow)
	t.Logf("song for lyrics: title=%q artists=%q album=%q dur=%d", song.Title, song.Artists, song.Album, song.Duration)

	up, err := it.UpNext(ctx, songRow.VideoID, 10)
	if err != nil {
		t.Fatalf("UpNext: %v", err)
	}
	t.Logf("up next: %d songs", len(up))
	if len(up) == 0 {
		t.Fatal("UpNext returned no songs")
	}
	for i, r := range up {
		if i >= 3 {
			break
		}
		t.Logf("  %s | %s | %ds", r.Title, r.Artists, r.Duration)
	}
	if up[0].Duration == 0 {
		t.Error("up next song has no duration")
	}

	ytLyr, err := it.YouTubeLyrics(ctx, song.VideoID)
	if err != nil {
		t.Logf("YouTubeLyrics err: %v", err)
	} else {
		t.Logf("YouTubeLyrics: %d lines synced=%v source=%q first=%q", len(ytLyr.Lines), ytLyr.Synced, ytLyr.Source, ytLyr.Lines[0].Text)
	}
	lrc, err := it.LrcLib(ctx, song)
	if err != nil {
		t.Logf("LrcLib err: %v", err)
	} else {
		t.Logf("LrcLib: %d lines synced=%v first=%q firstMs=%d", len(lrc.Lines), lrc.Synced, lrc.Lines[0].Text, lrc.Lines[0].TimeMs)
	}
	if ytLyr.Lines == nil && lrc.Lines == nil {
		t.Error("no lyrics from either provider")
	}
}

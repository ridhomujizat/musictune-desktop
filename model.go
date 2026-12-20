package main

import (
	"strconv"
	"strings"
)

// Song is a playable track from YouTube Music.
type Song struct {
	VideoID   string `json:"videoId"`
	Title     string `json:"title"`
	Artists   string `json:"artists"`
	Album     string `json:"album,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
	Duration  int    `json:"duration,omitempty"` // seconds
	// UID is unique within the list that shows it, used as a row key.
	UID string `json:"-"`
	// ContextID and Index point at a registered play list, so a row in an
	// album, playlist, search result or home shelf plays that list as its queue.
	ContextID string `json:"-"`
	Index     int    `json:"-"`
}

// RowItem is anything shown in a card or a result row: a song, an album, a
// playlist, an artist or a category page.
type RowItem struct {
	UID          string
	Kind         string // song, album, playlist, artist, category
	Title        string
	Subtitle     string
	Thumbnail    string
	Duration     int
	VideoID      string
	BrowseID     string
	BrowseParams string
	ContextID    string
	Index        int
}

// Shelf is a titled horizontal collection of cards.
type Shelf struct {
	UID   string
	Title string
	Items []RowItem
}

// BrowsePage is an album, playlist, artist or category page.
type BrowsePage struct {
	Title     string
	Subtitle  string
	Thumbnail string
	Songs     []Song
	Shelves   []Shelf
}

// Chip is one category chip at the top of the home feed.
type Chip struct {
	Title  string
	Params string
}

// HomePage is the chips and shelves of the home feed.
type HomePage struct {
	Chips   []Chip
	Shelves []Shelf
}

// NavButton is one shortcut of the Explore page or a Moods & genres grid.
type NavButton struct {
	Title    string
	BrowseID string
	Params   string
}

// NavGroup is a titled grid of nav buttons (Moods & moments, Genres).
type NavGroup struct {
	Title   string
	Buttons []NavButton
}

// ExplorePage is the discovery page: shortcut buttons and its shelves.
type ExplorePage struct {
	Moods   []NavButton
	Shelves []Shelf
}

// PlayStat counts how often a track was played, for the stats page.
type PlayStat struct {
	VideoID string `json:"videoId"`
	Title   string `json:"title"`
	Artists string `json:"artists,omitempty"`
	Count   int    `json:"count"`
	Seconds int    `json:"seconds,omitempty"` // length of the track
}

// LyricLine is one line of lyrics, with its start time when synced.
type LyricLine struct {
	Index  int
	TimeMs int64
	Text   string
}

// Lyrics is what a lyrics provider returned.
type Lyrics struct {
	Lines  []LyricLine
	Synced bool
	Source string
}

// StreamInfo is a resolved audio stream.
type StreamInfo struct {
	URL       string
	Itag      int
	MimeType  string
	Bitrate   int
	Size      int64
	UserAgent string
	Origin    string
	Referer   string
}

// AccountInfo is who is signed in, with their profile picture when known.
type AccountInfo struct {
	Name      string
	Email     string
	Thumbnail string
}

func songThumb(videoID string) string {
	if videoID == "" {
		return ""
	}
	return "https://i.ytimg.com/vi/" + videoID + "/mqdefault.jpg"
}

// parseDuration reads "3:56" or "1:02:03" into seconds.
func parseDuration(s string) int {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	total := 0
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return 0
		}
		total = total*60 + n
	}
	return total
}

func fmtDuration(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	t := int(seconds)
	h := t / 3600
	m := (t % 3600) / 60
	s := t % 60
	if h > 0 {
		return strconv.Itoa(h) + ":" + pad2(m) + ":" + pad2(s)
	}
	return strconv.Itoa(m) + ":" + pad2(s)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// parseLRC reads a synced lyrics file ("[mm:ss.xx] line") into lines. It
// returns plain lines when the LRC has no timestamps.
func parseLRC(src string) []LyricLine {
	var lines []LyricLine
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		var times []int64
		for strings.HasPrefix(line, "[") {
			end := strings.Index(line, "]")
			if end < 0 {
				break
			}
			tag := line[1:end]
			line = strings.TrimSpace(line[end+1:])
			if ms, ok := parseLRCTime(tag); ok {
				times = append(times, ms)
			}
		}
		if len(times) == 0 || line == "" {
			if line != "" {
				lines = append(lines, LyricLine{Text: line})
			}
			continue
		}
		for _, ms := range times {
			lines = append(lines, LyricLine{TimeMs: ms, Text: line})
		}
	}
	sortLyricLines(lines)
	for i := range lines {
		lines[i].Index = i
	}
	return lines
}

func parseLRCTime(tag string) (int64, bool) {
	parts := strings.Split(tag, ":")
	if len(parts) != 2 {
		return 0, false
	}
	m, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, false
	}
	secParts := strings.SplitN(parts[1], ".", 2)
	sec, err := strconv.Atoi(secParts[0])
	if err != nil {
		return 0, false
	}
	frac := int64(0)
	if len(secParts) == 2 {
		f := secParts[1]
		for len(f) < 3 {
			f += "0"
		}
		n, err := strconv.Atoi(f[:3])
		if err != nil {
			return 0, false
		}
		frac = int64(n)
	}
	return int64(m)*60_000 + int64(sec)*1000 + frac, true
}

func sortLyricLines(lines []LyricLine) {
	for i := 1; i < len(lines); i++ {
		for j := i; j > 0 && lines[j].TimeMs < lines[j-1].TimeMs; j-- {
			lines[j], lines[j-1] = lines[j-1], lines[j]
		}
	}
}

func linesAreSynced(lines []LyricLine) bool {
	if len(lines) == 0 {
		return false
	}
	anyTime := false
	for _, l := range lines {
		if l.TimeMs < 0 {
			return false
		}
		if l.TimeMs > 0 {
			anyTime = true
		}
	}
	return anyTime
}

package main

import (
	"context"
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// clientProfile mirrors a YouTube client profile from ArchiveTune's
// innertube/youtube_clients.json.
type clientProfile struct {
	Name              string
	Version           string
	ClientID          string // X-YouTube-Client-Name
	UserAgent         string
	OSName            string
	OSVersion         string
	DeviceMake        string
	DeviceModel       string
	AndroidSdkVersion string
	Origin            string
	Referer           string
	Login             bool // supports cookie authentication
}

var (
	profileWebRemix = clientProfile{
		Name: "WEB_REMIX", Version: "1.20260707.12.00", ClientID: "67",
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0",
		Origin:    "https://music.youtube.com", Referer: "https://music.youtube.com/", Login: true,
	}
	profileAndroidVR = clientProfile{
		Name: "ANDROID_VR", Version: "1.65.10", ClientID: "28",
		UserAgent: "com.google.android.apps.youtube.vr.oculus/1.65.10 (Linux; U; Android 12L; eureka-user Build/SQ3A.220605.009.A1) gzip",
		OSName:    "Android", OSVersion: "12L", DeviceMake: "Oculus", DeviceModel: "Quest 3", AndroidSdkVersion: "32",
		Origin: "https://www.youtube.com", Referer: "https://www.youtube.com/",
	}
	profileAndroidVR143 = clientProfile{
		Name: "ANDROID_VR", Version: "1.43.32", ClientID: "28",
		UserAgent: "com.google.android.apps.youtube.vr.oculus/1.43.32 (Linux; U; Android 12; en_US; Quest 3; Build/SQ3A.220605.009.A1; Cronet/107.0.5284.2)",
		OSName:    "Android", OSVersion: "12", DeviceMake: "Oculus", DeviceModel: "Quest 3", AndroidSdkVersion: "32",
		Origin: "https://www.youtube.com", Referer: "https://www.youtube.com/",
	}
	profileVisionOS = clientProfile{
		Name: "VISIONOS", Version: "1.02", ClientID: "101",
		UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_7_3) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15",
		OSName:    "visionOS", OSVersion: "1.3.21O771", DeviceMake: "Apple", DeviceModel: "RealityDevice14,1",
		Origin: "https://www.youtube.com", Referer: "https://www.youtube.com/",
	}
	profileAndroidMusic = clientProfile{
		Name: "ANDROID_MUSIC", Version: "7.27.52", ClientID: "21",
		UserAgent: "com.google.android.apps.youtube.music/7.27.52 (Linux; U; Android 15; en_US; Pixel 9 Pro; Build/AP4A.250205.002; Cronet/132.0.6834.79) gzip",
		OSName:    "Android", OSVersion: "15", DeviceMake: "Google", DeviceModel: "Pixel 9 Pro", AndroidSdkVersion: "35",
		Origin: "https://www.youtube.com", Referer: "https://www.youtube.com/",
	}
)

// InnerTube is the YouTube Music API client: browse, search, player, lyrics
// and the account menu, spoken to over the InnerTube endpoints ArchiveTune
// uses.
type InnerTube struct {
	http *http.Client

	mu      sync.Mutex
	visitor string
	cookie  string
	hl, gl  string
}

func NewInnerTube() *InnerTube {
	return &InnerTube{
		http: &http.Client{Timeout: 25 * time.Second},
		hl:   "en",
		gl:   "US",
	}
}

func (it *InnerTube) SetCookie(c string) {
	it.mu.Lock()
	it.cookie = strings.TrimSpace(c)
	it.mu.Unlock()
}

func (it *InnerTube) HasCookie() bool {
	it.mu.Lock()
	defer it.mu.Unlock()
	return it.cookie != ""
}

// HasAuth reports whether the client calls YouTube as a signed-in user.
func (it *InnerTube) HasAuth() bool {
	it.mu.Lock()
	defer it.mu.Unlock()
	return it.cookie != ""
}

func (it *InnerTube) visitorData() string {
	it.mu.Lock()
	defer it.mu.Unlock()
	return it.visitor
}

func (it *InnerTube) setVisitor(v string) {
	if v == "" {
		return
	}
	it.mu.Lock()
	if it.visitor == "" {
		it.visitor = v
	}
	it.mu.Unlock()
}

// post calls an InnerTube endpoint with the given client profile. login
// adds the cookie and SAPISIDHASH authorization when a cookie is set.
func (it *InnerTube) post(ctx context.Context, p clientProfile, endpoint string, body map[string]any, login bool) (map[string]any, error) {
	it.mu.Lock()
	cookie := it.cookie
	visitor := it.visitor
	it.mu.Unlock()

	client := map[string]any{
		"clientName":    p.Name,
		"clientVersion": p.Version,
		"hl":            it.hl,
		"gl":            it.gl,
	}
	if visitor != "" {
		client["visitorData"] = visitor
	}
	if p.OSName != "" {
		client["osName"] = p.OSName
	}
	if p.OSVersion != "" {
		client["osVersion"] = p.OSVersion
	}
	if p.DeviceMake != "" {
		client["deviceMake"] = p.DeviceMake
	}
	if p.DeviceModel != "" {
		client["deviceModel"] = p.DeviceModel
	}
	if p.AndroidSdkVersion != "" {
		client["androidSdkVersion"] = p.AndroidSdkVersion
	}
	body["context"] = map[string]any{"client": client}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Origin+"/youtubei/v1/"+endpoint+"?prettyPrint=false", strings.NewReader(string(payload)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-YouTube-Client-Name", p.ClientID)
	req.Header.Set("X-YouTube-Client-Version", p.Version)
	req.Header.Set("X-Origin", p.Origin)
	req.Header.Set("Referer", p.Referer)
	req.Header.Set("User-Agent", p.UserAgent)
	req.Header.Set("X-Goog-Api-Format-Version", "1")
	if visitor != "" {
		req.Header.Set("X-Goog-Visitor-Id", visitor)
	}
	if login && p.Login && cookie != "" {
		req.Header.Set("cookie", cookie)
		req.Header.Set("X-Goog-AuthUser", "0")
		if auth, ok := sapisidHash(cookie, p.Origin); ok {
			req.Header.Set("Authorization", auth)
		}
	}

	resp, err := it.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		msg := string(raw)
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("YouTubeMusic HTTP %d: %s", resp.StatusCode, msg)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("YouTubeMusic: respons tidak valid: %w", err)
	}
	var rc struct {
		ResponseContext struct {
			VisitorData string `json:"visitorData"`
		} `json:"responseContext"`
	}
	if json.Unmarshal(raw, &rc) == nil {
		it.setVisitor(rc.ResponseContext.VisitorData)
	}
	return out, nil
}

// sapisidHash computes the SAPISIDHASH Authorization value YouTube web
// clients use, from the SAPISID cookie (or its __Secure variants).
func sapisidHash(cookie, origin string) (string, bool) {
	values := map[string]string{}
	for _, part := range strings.Split(cookie, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 {
			values[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		}
	}
	var sapisid string
	for _, name := range []string{"SAPISID", "__Secure-3PAPISID", "__Secure-1PAPISID"} {
		if v := values[name]; v != "" {
			sapisid = v
			break
		}
	}
	if sapisid == "" {
		return "", false
	}
	ts := time.Now().Unix()
	sum := sha1.Sum([]byte(fmt.Sprintf("%d %s %s", ts, sapisid, origin)))
	return fmt.Sprintf("SAPISIDHASH %d_%x", ts, sum), true
}

// ensureVisitor gets a visitorData from a small WEB_REMIX search when the
// app has not seen one yet.
func (it *InnerTube) ensureVisitor(ctx context.Context) string {
	if v := it.visitorData(); v != "" {
		return v
	}
	_, _ = it.post(ctx, profileWebRemix, "search", map[string]any{"query": "music"}, false)
	return it.visitorData()
}

// ---- Endpoints ----

// webRemixPost calls a WEB_REMIX endpoint signed in when the app has an
// account, falling back to an anonymous call when the signed-in request
// is refused: an expired or unsupported token must not break browsing.
func (it *InnerTube) webRemixPost(ctx context.Context, endpoint string, body map[string]any) (map[string]any, error) {
	auth := it.HasAuth()
	resp, err := it.post(ctx, profileWebRemix, endpoint, body, auth)
	if err != nil && auth {
		return it.post(ctx, profileWebRemix, endpoint, body, false)
	}
	return resp, err
}

// Home fetches the home feed: its category chips and shelves. params
// comes from a chip and filters the feed; the explore shelves are mixed in
// for the unfiltered feed so there is always something to browse.
func (it *InnerTube) Home(ctx context.Context, params string) (HomePage, error) {
	var page HomePage
	body := map[string]any{"browseId": "FEmusic_home"}
	if params != "" {
		body["params"] = params
	}
	resp, err := it.webRemixPost(ctx, "browse", body)
	if err != nil {
		return page, err
	}
	page.Chips = parseHomeChips(resp)
	page.Shelves = append(page.Shelves, parseHomeShelves(resp)...)
	if params == "" {
		if explore, err := it.webRemixPost(ctx, "browse", map[string]any{"browseId": "FEmusic_explore"}); err == nil {
			page.Shelves = appendUniqueShelves(page.Shelves, parseHomeShelves(explore))
		}
	}
	return page, nil
}

// Explore fetches the Explore discovery page: its shortcut buttons and
// shelves.
func (it *InnerTube) Explore(ctx context.Context) (ExplorePage, error) {
	resp, err := it.webRemixPost(ctx, "browse", map[string]any{"browseId": "FEmusic_explore"})
	if err != nil {
		return ExplorePage{}, err
	}
	return ExplorePage{Moods: parseNavButtons(resp), Shelves: parseHomeShelves(resp)}, nil
}

// MoodsGenres fetches the Moods & genres grids.
func (it *InnerTube) MoodsGenres(ctx context.Context) ([]NavGroup, error) {
	resp, err := it.webRemixPost(ctx, "browse", map[string]any{"browseId": "FEmusic_moods_and_genres"})
	if err != nil {
		return nil, err
	}
	return parseMoodsGenres(resp), nil
}

// Library fetches one library collection of the signed-in account.
func (it *InnerTube) Library(ctx context.Context, kind string) ([]RowItem, error) {
	id := map[string]string{
		"playlists": "FEmusic_liked_playlists",
		"songs":     "FEmusic_liked_videos",
		"albums":    "FEmusic_liked_albums",
		"artists":   "FEmusic_library_corpus_artists",
		"podcasts":  "FEmusic_library_corpus_podcasts",
	}[kind]
	if id == "" {
		return nil, fmt.Errorf("koleksi tidak dikenal: %s", kind)
	}
	resp, err := it.webRemixPost(ctx, "browse", map[string]any{"browseId": id})
	if err != nil {
		return nil, err
	}
	return parseLibraryRows(resp), nil
}

// Search searches YouTube Music for songs, albums, playlists and artists.
func (it *InnerTube) Search(ctx context.Context, query string) ([]RowItem, error) {
	resp, err := it.webRemixPost(ctx, "search", map[string]any{"query": query})
	if err != nil {
		return nil, err
	}
	rows := parseSearchRows(resp)
	if len(rows) == 0 {
		return nil, fmt.Errorf("tidak ada hasil untuk %q", query)
	}
	return rows, nil
}

// Browse loads an album, playlist, artist or library page.
func (it *InnerTube) Browse(ctx context.Context, id, params string) (BrowsePage, error) {
	body := map[string]any{"browseId": id}
	if params != "" {
		body["params"] = params
	}
	resp, err := it.webRemixPost(ctx, "browse", body)
	if err != nil {
		return BrowsePage{}, err
	}
	return parseBrowseResponse(resp)
}

// UpNext fetches YouTube Music's own "Up next" queue for a song: the radio
// mix the real app plays after it (playlist RDAMVM<videoId>). It returns up
// to limit recommended songs, without the seed song itself.
func (it *InnerTube) UpNext(ctx context.Context, videoID string, limit int) ([]Song, error) {
	if videoID == "" {
		return nil, nil
	}
	it.ensureVisitor(ctx)
	resp, err := it.webRemixPost(ctx, "music/get_queue", map[string]any{
		"playlistId":  "RDAMVM" + videoID,
		"videoId":     videoID,
		"isAudioOnly": true,
	})
	if err != nil {
		return nil, err
	}
	return parseQueueSongs(resp, videoID, limit), nil
}

// Stream resolves a playable audio stream for videoID, trying the clients
// that return direct format URLs without a PO token.
func (it *InnerTube) Stream(ctx context.Context, videoID string) (StreamInfo, error) {
	it.ensureVisitor(ctx)
	// VISIONOS first: its URLs serve the whole file. ANDROID_VR 1.65.10
	// hands out URLs that only serve the first 1 MiB (the rest is HTTP
	// 403), which cuts songs off after about a minute, so it is only a
	// fallback checked by rangeAccessible below.
	// VISIONOS first: its URLs serve the whole file. A fresh resolve may
	// mint a URL whose session is limited to the first megabyte, so the
	// boundary probe screens it and the request is retried for a better
	// URL; the VR clients are fallbacks checked the same way.
	profiles := []clientProfile{profileVisionOS, profileVisionOS, profileVisionOS, profileAndroidVR, profileAndroidVR143}
	var lastErr error
	var fallback *StreamInfo
	for _, p := range profiles {
		body := map[string]any{
			"videoId":        videoID,
			"contentCheckOk": true,
			"racyCheckOk":    true,
		}
		resp, err := it.post(ctx, p, "player", body, false)
		if err != nil {
			lastErr = err
			continue
		}
		var pr struct {
			PlayabilityStatus struct {
				Status string `json:"status"`
				Reason string `json:"reason"`
			} `json:"playabilityStatus"`
			StreamingData struct {
				AdaptiveFormats []struct {
					Itag          int    `json:"itag"`
					MimeType      string `json:"mimeType"`
					Bitrate       int    `json:"bitrate"`
					URL           string `json:"url"`
					ContentLength string `json:"contentLength"`
				} `json:"adaptiveFormats"`
			} `json:"streamingData"`
		}
		raw, _ := json.Marshal(resp)
		_ = json.Unmarshal(raw, &pr)
		if pr.PlayabilityStatus.Status != "OK" {
			lastErr = fmt.Errorf("video %s: %s %s", videoID, pr.PlayabilityStatus.Status, pr.PlayabilityStatus.Reason)
			continue
		}
		if info, ok := pickAudioFormat(pr.StreamingData.AdaptiveFormats, p.UserAgent, p.Origin, p.Referer); ok {
			if rangeAccessible(ctx, info) {
				return info, nil
			}
			if p.Name == "VISIONOS" && fallback == nil {
				// Even a URL that only serves its first megabyte can start
				// the song; a mid-stream refusal resumes on a fresh URL.
				f := info
				fallback = &f
			}
			lastErr = fmt.Errorf("video %s: URL stream hanya melayani sebagian file", videoID)
			continue
		}
		lastErr = fmt.Errorf("video %s: tidak ada format audio yang bisa diputar", videoID)
	}
	if fallback != nil {
		return *fallback, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("video %s: stream tidak ditemukan", videoID)
	}
	return StreamInfo{}, lastErr
}

func pickAudioFormat(formats []struct {
	Itag          int    `json:"itag"`
	MimeType      string `json:"mimeType"`
	Bitrate       int    `json:"bitrate"`
	URL           string `json:"url"`
	ContentLength string `json:"contentLength"`
}, userAgent, origin, referer string) (StreamInfo, bool) {
	type candidate struct {
		itag, bitrate int
		mime, url     string
		size          int64
		rank          int
	}
	var best *candidate
	for _, f := range formats {
		if f.URL == "" {
			continue
		}
		rank := 0
		switch {
		case f.Itag == 140:
			rank = 100 // AAC-LC 128k in MP4: decodable everywhere
		case f.Itag == 139:
			rank = 40 // HE-AAC: may not decode with the Go decoder
		case strings.HasPrefix(f.MimeType, "audio/mp4"):
			rank = 60
		default:
			continue // WebM/Opus has no decoder in this app
		}
		size, _ := strconv.ParseInt(f.ContentLength, 10, 64)
		c := candidate{itag: f.Itag, bitrate: f.Bitrate, mime: f.MimeType, url: f.URL, size: size, rank: rank}
		if best == nil || c.rank > best.rank || (c.rank == best.rank && c.bitrate > best.bitrate) {
			best = &c
		}
	}
	if best == nil {
		return StreamInfo{}, false
	}
	return StreamInfo{URL: best.url, Itag: best.itag, MimeType: best.mime, Bitrate: best.bitrate, Size: best.size, UserAgent: userAgent, Origin: origin, Referer: referer}, true
}

// rangeAccessible checks that a stream URL serves bytes past the first
// megabyte: some clients (ANDROID_VR) return URLs YouTube only lets a
// player read the first ~1 MiB of, which would cut a song off midway.
func rangeAccessible(ctx context.Context, info StreamInfo) bool {
	// Read a real window past the first megabyte, as a song will: some
	// URLs serve the opening megabyte to anybody and refuse the rest with
	// 403, which would cut playback off about a minute in. The headers are
	// the ones the media fetch will use, and the bytes have to arrive.
	start := int64(1 << 20)
	if info.Size > 0 && info.Size <= start+64<<10 {
		start = 0
	}
	end := start + 64<<10 - 1
	if info.Size > 0 && end >= info.Size {
		end = info.Size - 1
	}
	pctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return false
	}
	setMediaHeaders(req, info)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return false
	}
	buf := make([]byte, 16<<10)
	got, _ := io.ReadFull(io.LimitReader(resp.Body, int64(len(buf))), buf)
	return got >= 8<<10
}

// parseClientTag reads the client (`c=`) a googlevideo URL says minted it.
func parseClientTag(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.HasSuffix(u.Host, "googlevideo.com") {
		return ""
	}
	return strings.ToUpper(u.Query().Get("c"))
}

// setMediaHeaders dresses a media fetch as the client that minted the URL:
// googlevideo compares the User-Agent, Origin and Referer against the URL
// and throttles or refuses a mismatch with 403.
func setMediaHeaders(req *http.Request, info StreamInfo) {
	if info.UserAgent != "" {
		req.Header.Set("User-Agent", info.UserAgent)
	}
	if info.Origin != "" {
		req.Header.Set("Origin", info.Origin)
	}
	if info.Referer != "" {
		req.Header.Set("Referer", info.Referer)
	}
	req.Header.Set("Accept-Encoding", "identity")
}

// Account asks the account menu who the cookie signs in as.
func (it *InnerTube) Account(ctx context.Context) (AccountInfo, error) {
	resp, err := it.post(ctx, profileWebRemix, "account/account_menu", map[string]any{}, true)
	if err != nil {
		return AccountInfo{}, err
	}
	actions := asSlice(resp["actions"])
	for _, a := range actions {
		popup := asMap(asMap(asMap(a)["openPopupAction"])["popup"])
		menu := asMap(popup["multiPageMenuRenderer"])
		header := asMap(asMap(menu["header"])["activeAccountHeaderRenderer"])
		if header == nil {
			continue
		}
		name := strings.TrimSpace(textOf(header["accountName"]))
		email := strings.TrimSpace(textOf(header["email"]))
		if name != "" || email != "" {
			return AccountInfo{Name: name, Email: email, Thumbnail: thumbFrom(header)}, nil
		}
	}
	return AccountInfo{}, errNotSignedIn
}

// errNotSignedIn is YouTube answering that the cookie signs no one in, as
// opposed to a request that failed on the way.
var errNotSignedIn = errors.New("cookie tidak valid atau belum login ke YouTube Music")

// lyricsBrowseEndpoint returns the "MPLYt…" browse endpoint of a track's
// lyrics, read from the next (watch next) response.
func (it *InnerTube) lyricsBrowseEndpoint(ctx context.Context, videoID string) (string, string, error) {
	resp, err := it.webRemixPost(ctx, "next", map[string]any{
		"videoId":                       videoID,
		"isAudioOnly":                   true,
		"enablePersistentPlaylistPanel": true,
	})
	if err != nil {
		return "", "", err
	}
	for _, be := range findAll(resp, "browseEndpoint") {
		beMap := asMap(be)
		id := asString(beMap["browseId"])
		pageType := asString(asMap(asMap(beMap["browseEndpointContextSupportedConfigs"])["browseEndpointContextMusicConfig"])["pageType"])
		if strings.HasPrefix(id, "MPLYt") || pageType == "MUSIC_PAGE_TYPE_TRACK_LYRICS" {
			return id, asString(beMap["params"]), nil
		}
	}
	return "", "", fmt.Errorf("lirik YouTube Music tidak ditemukan")
}

// YouTubeLyrics fetches the lyrics of a track from YouTube Music: timed
// lines from the Android Music client when it has them, otherwise the
// description shelf from WEB_REMIX.
func (it *InnerTube) YouTubeLyrics(ctx context.Context, videoID string) (Lyrics, error) {
	browseID, params, err := it.lyricsBrowseEndpoint(ctx, videoID)
	if err != nil {
		return Lyrics{}, err
	}
	body := map[string]any{"browseId": browseID}
	if params != "" {
		body["params"] = params
	}
	// Timed lyrics through the Android Music client.
	if resp, err := it.post(ctx, profileAndroidMusic, "browse", body, false); err == nil {
		if lines := parseTimedLyrics(resp); len(lines) > 0 {
			return Lyrics{Lines: lines, Synced: linesAreSynced(lines), Source: "YouTube Music"}, nil
		}
	}
	// Plain lyrics from the description shelf.
	resp, err := it.post(ctx, profileWebRemix, "browse", body, false)
	if err != nil {
		return Lyrics{}, err
	}
	desc := asMap(asMap(firstFind(resp, "musicDescriptionShelfRenderer"))["description"])
	plain := strings.TrimSpace(textOf(desc))
	if plain == "" {
		return Lyrics{}, fmt.Errorf("lirik YouTube Music kosong")
	}
	var lines []LyricLine
	for _, l := range strings.Split(plain, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		lines = append(lines, LyricLine{Index: len(lines), TimeMs: -1, Text: l})
	}
	return Lyrics{Lines: lines, Synced: false, Source: "YouTube Music"}, nil
}

// LrcLib fetches lyrics from lrclib.net, which has synced lyrics for many
// tracks.
func (it *InnerTube) LrcLib(ctx context.Context, song Song) (Lyrics, error) {
	q := url.Values{}
	q.Set("artist_name", song.Artists)
	q.Set("track_name", song.Title)
	if song.Album != "" {
		q.Set("album_name", song.Album)
	}
	if song.Duration > 0 {
		q.Set("duration", strconv.Itoa(song.Duration))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://lrclib.net/api/get?"+q.Encode(), nil)
	if err != nil {
		return Lyrics{}, err
	}
	req.Header.Set("User-Agent", "ArchiveTune Desktop (https://github.com/rukamori/ArchiveTune)")
	resp, err := it.http.Do(req)
	if err != nil {
		return Lyrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Lyrics{}, fmt.Errorf("lirik tidak ditemukan di LrcLib")
	}
	if resp.StatusCode >= 400 {
		return Lyrics{}, fmt.Errorf("LrcLib HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return Lyrics{}, err
	}
	var out struct {
		SyncedLyrics string `json:"syncedLyrics"`
		PlainLyrics  string `json:"plainLyrics"`
		Instrumental bool   `json:"instrumental"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Lyrics{}, err
	}
	if out.SyncedLyrics != "" {
		lines := parseLRC(out.SyncedLyrics)
		if linesAreSynced(lines) {
			return Lyrics{Lines: lines, Synced: true, Source: "LrcLib"}, nil
		}
		return Lyrics{Lines: lines, Synced: linesAreSynced(lines), Source: "LrcLib"}, nil
	}
	if out.PlainLyrics != "" {
		var lines []LyricLine
		for _, l := range strings.Split(out.PlainLyrics, "\n") {
			l = strings.TrimSpace(l)
			if l == "" {
				continue
			}
			lines = append(lines, LyricLine{Index: len(lines), TimeMs: -1, Text: l})
		}
		return Lyrics{Lines: lines, Synced: false, Source: "LrcLib"}, nil
	}
	return Lyrics{}, fmt.Errorf("lirik tidak tersedia")
}

// ---- JSON helpers ----

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func numOf(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	}
	return 0
}

// findAll returns every value stored under key, in document order.
func findAll(v any, key string) []any {
	var out []any
	var walk func(any)
	walk = func(node any) {
		switch x := node.(type) {
		case map[string]any:
			if val, ok := x[key]; ok {
				out = append(out, val)
			}
			for _, child := range x {
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(v)
	return out
}

func firstFind(v any, key string) any {
	all := findAll(v, key)
	if len(all) == 0 {
		return nil
	}
	return all[0]
}

// textOf reads a YouTube "text" object: simpleText or runs[].text.
func textOf(v any) string {
	m := asMap(v)
	if m == nil {
		return ""
	}
	if s, ok := m["simpleText"].(string); ok {
		return s
	}
	var b strings.Builder
	for _, r := range asSlice(m["runs"]) {
		b.WriteString(asString(asMap(r)["text"]))
	}
	return b.String()
}

var thumbSizeRe = regexp.MustCompile(`=w\d+-h\d+`)

// thumbFrom picks the largest thumbnail URL found within holder.
func thumbFrom(holder any) string {
	best := ""
	bestW := -1
	for _, th := range findAll(holder, "thumbnails") {
		for _, item := range asSlice(th) {
			m := asMap(item)
			w := int(numOf(m["width"]))
			u := asString(m["url"])
			if u != "" && w > bestW {
				bestW = w
				best = u
			}
		}
	}
	if best != "" && bestW < 300 && strings.Contains(best, "=w") {
		best = thumbSizeRe.ReplaceAllString(best, "=w300-h300")
	}
	return best
}

// ---- Response parsing ----

func kindFromBrowse(pageType, browseID string) string {
	switch {
	case strings.Contains(pageType, "ALBUM"):
		return "album"
	case strings.Contains(pageType, "PLAYLIST"):
		return "playlist"
	case strings.Contains(pageType, "ARTIST"):
		return "artist"
	case strings.Contains(pageType, "LYRICS"):
		return "lyrics"
	case strings.HasPrefix(browseID, "MPREb"):
		return "album"
	case strings.HasPrefix(browseID, "VL"):
		return "playlist"
	case strings.HasPrefix(browseID, "UC"):
		return "artist"
	case browseID != "":
		return "category"
	}
	return ""
}

func navOf(endpoint any) (videoID, browseID, params, pageType string) {
	nav := asMap(endpoint)
	if we := asMap(nav["watchEndpoint"]); we != nil {
		videoID = asString(we["videoId"])
	}
	if be := asMap(nav["browseEndpoint"]); be != nil {
		browseID = asString(be["browseId"])
		params = asString(be["params"])
		pageType = asString(asMap(asMap(be["browseEndpointContextSupportedConfigs"])["browseEndpointContextMusicConfig"])["pageType"])
	}
	return
}

// parseResponsiveRow reads a musicResponsiveListItemRenderer: a row of a
// search result, song list or song shelf.
func parseResponsiveRow(item map[string]any) (RowItem, bool) {
	flex := asSlice(item["flexColumns"])
	if len(flex) == 0 {
		return RowItem{}, false
	}
	col0 := asMap(asMap(asMap(flex[0])["musicResponsiveListItemFlexColumnRenderer"])["text"])
	title := strings.TrimSpace(textOf(col0))
	if title == "" {
		return RowItem{}, false
	}

	// The second column holds the subtitle runs: a type label ("Song",
	// "Video", "Album", …), the artist, view counts and the duration,
	// separated by " • " runs.
	var parts []string
	if len(flex) > 1 {
		parts = parseSubtitleParts(asMap(asMap(asMap(flex[1])["musicResponsiveListItemFlexColumnRenderer"])["text"]))
	}
	typeLabel, dur, subtitle := tidySubtitleParts(parts)
	if dur == 0 {
		if fixed := asSlice(item["fixedColumns"]); len(fixed) > 0 {
			dur = parseDuration(textOf(asMap(asMap(fixed[0])["musicResponsiveListItemFixedColumnRenderer"])["text"]))
		}
	}

	var videoID, browseID, params, pageType string
	if runs := asSlice(col0["runs"]); len(runs) > 0 {
		videoID, browseID, params, pageType = navOf(asMap(runs[0])["navigationEndpoint"])
	}
	if videoID == "" {
		for _, ov := range findAll(item, "musicPlayButtonRenderer") {
			if we := asMap(asMap(asMap(ov)["playNavigationEndpoint"])["watchEndpoint"]); we != nil {
				if v := asString(we["videoId"]); v != "" {
					videoID = v
					break
				}
			}
		}
	}
	if browseID == "" {
		for _, nav := range findAll(item, "navigationEndpoint") {
			var vid string
			vid, browseID, params, pageType = navOf(nav)
			if vid != "" && videoID == "" {
				videoID = vid
			}
			if browseID != "" || videoID != "" {
				break
			}
		}
	}
	kind := "song"
	if videoID == "" {
		kind = kindFromLabel(typeLabel)
		if kind == "" {
			kind = kindFromBrowse(pageType, browseID)
		}
		if kind == "" {
			return RowItem{}, false
		}
	}
	row := RowItem{
		Kind: kind, Title: title, Subtitle: subtitle, Duration: dur,
		VideoID: videoID, BrowseID: browseID, BrowseParams: params,
	}
	if videoID != "" {
		row.Thumbnail = songThumb(videoID)
	} else {
		row.Thumbnail = thumbFrom(item)
	}
	return row, true
}

func isItemTypeLabel(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "song", "video", "episode", "album", "single", "ep", "playlist", "artist",
		"profile", "podcast", "mix", "radio", "upload", "library", "audiobook", "live", "show":
		return true
	}
	return false
}

// parseSubtitleParts splits subtitle runs on the " • " separator runs,
// keeping text joined by other runs (as " & ") in one part.
func parseSubtitleParts(txt map[string]any) []string {
	if txt == nil {
		return nil
	}
	var parts []string
	runs := asSlice(txt["runs"])
	if len(runs) > 0 {
		var cur strings.Builder
		flush := func() {
			if s := strings.TrimSpace(cur.String()); s != "" {
				parts = append(parts, s)
			}
			cur.Reset()
		}
		for _, r := range runs {
			t := asString(asMap(r)["text"])
			trimmed := strings.TrimSpace(t)
			if trimmed == "•" || trimmed == "·" {
				flush()
				continue
			}
			cur.WriteString(t)
		}
		flush()
		return parts
	}
	if st := strings.TrimSpace(textOf(txt)); st != "" {
		for _, p := range strings.Split(st, " • ") {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
	}
	return parts
}

// tidySubtitleParts pulls the type label ("Song", "Video", "Album", …),
// the duration and view counts out of subtitle parts, returning the
// label, the duration in seconds and the subtitle to show.
func tidySubtitleParts(parts []string) (typeLabel string, dur int, subtitle string) {
	if len(parts) > 0 && isItemTypeLabel(parts[0]) {
		typeLabel = parts[0]
		parts = parts[1:]
	}
	if len(parts) > 0 {
		if d := parseDuration(parts[len(parts)-1]); d > 0 {
			dur = d
			parts = parts[:len(parts)-1]
		}
	}
	var kept []string
	for _, p := range parts {
		if isViewCount(p) {
			continue
		}
		kept = append(kept, p)
	}
	return typeLabel, dur, strings.Join(kept, " • ")
}

func kindFromLabel(label string) string {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "album", "single", "ep", "audiobook":
		return "album"
	case "playlist", "mix", "radio", "upload", "library":
		return "playlist"
	case "artist", "profile":
		return "artist"
	case "song", "video", "episode", "podcast", "live", "show":
		return "song"
	}
	return ""
}

func isViewCount(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, " view") || strings.Contains(low, " subscriber")
}

// parseTwoRow reads a musicTwoRowItemRenderer: a card of an album,
// playlist, artist, category or video.
func parseTwoRow(item map[string]any) (RowItem, bool) {
	title := strings.TrimSpace(textOf(item["title"]))
	if title == "" {
		return RowItem{}, false
	}
	subtitle := strings.TrimSpace(textOf(item["subtitle"]))
	videoID, browseID, params, pageType := navOf(item["navigationEndpoint"])
	kind := ""
	if videoID != "" {
		kind = "song"
	} else {
		kind = kindFromBrowse(pageType, browseID)
		if kind == "" {
			return RowItem{}, false
		}
	}
	row := RowItem{
		Kind: kind, Title: title, Subtitle: subtitle,
		VideoID: videoID, BrowseID: browseID, BrowseParams: params,
	}
	if videoID != "" {
		row.Thumbnail = songThumb(videoID)
	} else {
		row.Thumbnail = thumbFrom(item)
	}
	return row, true
}

func parseShelfItems(contents []any) []RowItem {
	var items []RowItem
	for _, c := range contents {
		cm := asMap(c)
		if tr := asMap(cm["musicTwoRowItemRenderer"]); tr != nil {
			if r, ok := parseTwoRow(tr); ok {
				items = append(items, r)
			}
		}
		if ri := asMap(cm["musicResponsiveListItemRenderer"]); ri != nil {
			if r, ok := parseResponsiveRow(ri); ok {
				items = append(items, r)
			}
		}
	}
	return items
}

func carouselTitle(car map[string]any) string {
	header := asMap(car["header"])
	basic := asMap(header["musicCarouselShelfBasicHeaderRenderer"])
	title := strings.TrimSpace(textOf(basic["title"]))
	if title == "" {
		title = strings.TrimSpace(textOf(car["title"]))
	}
	return title
}

// parseHomeShelves reads the sections of a browse page (home, explore).
func parseHomeShelves(resp map[string]any) []Shelf {
	var shelves []Shelf
	for _, section := range findAll(resp, "sectionListRenderer") {
		for _, content := range asSlice(asMap(section)["contents"]) {
			cm := asMap(content)
			car := asMap(cm["musicCarouselShelfRenderer"])
			if car == nil {
				continue
			}
			items := parseShelfItems(asSlice(car["contents"]))
			if len(items) == 0 {
				continue
			}
			shelves = append(shelves, Shelf{Title: carouselTitle(car), Items: items})
		}
	}
	return shelves
}

// parseSearchRows reads all result rows of a search response.
func parseSearchRows(resp map[string]any) []RowItem {
	var rows []RowItem
	seen := map[string]bool{}
	add := func(r RowItem) {
		id := r.Kind + "|" + r.VideoID + "|" + r.BrowseID
		if seen[id] {
			return
		}
		seen[id] = true
		rows = append(rows, r)
	}
	for _, sh := range findAll(resp, "musicShelfRenderer") {
		for _, c := range asSlice(asMap(sh)["contents"]) {
			if ri := asMap(asMap(c)["musicResponsiveListItemRenderer"]); ri != nil {
				if r, ok := parseResponsiveRow(ri); ok {
					add(r)
				}
			}
		}
	}
	for _, is := range findAll(resp, "itemSectionRenderer") {
		for _, c := range asSlice(asMap(is)["contents"]) {
			if ri := asMap(asMap(c)["musicResponsiveListItemRenderer"]); ri != nil {
				if r, ok := parseResponsiveRow(ri); ok {
					add(r)
				}
			}
		}
	}
	// The top result card, when present.
	for _, c := range findAll(resp, "musicCardShelfRenderer") {
		cm := asMap(c)
		title := strings.TrimSpace(textOf(cm["title"]))
		if title == "" {
			continue
		}
		typeLabel, dur, sub := tidySubtitleParts(parseSubtitleParts(asMap(cm["subtitle"])))
		videoID, browseID, params, pageType := navOf(cm["onTap"])
		if videoID == "" && browseID == "" {
			continue
		}
		kind := "song"
		if videoID == "" {
			kind = kindFromLabel(typeLabel)
			if kind == "" {
				kind = kindFromBrowse(pageType, browseID)
			}
			if kind == "" {
				continue
			}
		}
		r := RowItem{Kind: kind, Title: title, Subtitle: sub, Duration: dur, VideoID: videoID, BrowseID: browseID, BrowseParams: params}
		if videoID != "" {
			r.Thumbnail = songThumb(videoID)
		} else {
			r.Thumbnail = thumbFrom(cm)
		}
		add(r)
	}
	return rows
}

// parseBrowseResponse reads an album, playlist, artist or library page.
func parseBrowseResponse(resp map[string]any) (BrowsePage, error) {
	var page BrowsePage
	// An album's artist sits in the header's strapline, apart from the
	// "Album • 1987" subtitle; its tracks leave the artist out entirely.
	artist := ""
	albumPage := false
	if h := asMap(firstFind(resp, "musicResponsiveHeaderRenderer")); h != nil {
		page.Title = strings.TrimSpace(textOf(h["title"]))
		page.Subtitle = strings.TrimSpace(textOf(h["subtitle"]))
		page.Thumbnail = thumbFrom(h)
		artist = strings.TrimSpace(textOf(h["straplineTextOne"]))
		albumPage = isAlbumKind(page.Subtitle)
	} else if h := asMap(firstFind(resp, "musicImmersiveHeaderRenderer")); h != nil {
		page.Title = strings.TrimSpace(textOf(h["title"]))
		page.Subtitle = strings.TrimSpace(textOf(h["subtitle"]))
		page.Thumbnail = thumbFrom(h)
	} else if h := asMap(firstFind(resp, "musicHeaderRenderer")); h != nil {
		page.Title = strings.TrimSpace(textOf(h["title"]))
		page.Subtitle = strings.TrimSpace(textOf(h["description"]))
		page.Thumbnail = thumbFrom(h)
	}
	if artist != "" && albumPage {
		page.Subtitle = withArtist(page.Subtitle, artist)
	}

	seen := map[string]bool{}
	for _, container := range append(findAll(resp, "musicPlaylistShelfRenderer"), findAll(resp, "musicShelfRenderer")...) {
		for _, it := range asSlice(asMap(container)["contents"]) {
			ri := asMap(asMap(it)["musicResponsiveListItemRenderer"])
			if ri == nil {
				continue
			}
			row, ok := parseResponsiveRow(ri)
			if !ok || row.Kind != "song" || row.VideoID == "" || seen[row.VideoID] {
				continue
			}
			seen[row.VideoID] = true
			page.Songs = append(page.Songs, rowToSong(row))
		}
	}
	if artist != "" && albumPage {
		for i := range page.Songs {
			if page.Songs[i].Artists == "" {
				page.Songs[i].Artists = artist
			}
		}
	}

	for _, c := range findAll(resp, "musicCarouselShelfRenderer") {
		car := asMap(c)
		items := parseShelfItems(asSlice(car["contents"]))
		if len(items) > 0 {
			page.Shelves = append(page.Shelves, Shelf{Title: carouselTitle(car), Items: items})
		}
	}
	for _, g := range findAll(resp, "gridRenderer") {
		items := parseShelfItems(asSlice(asMap(g)["items"]))
		if len(items) > 0 {
			page.Shelves = append(page.Shelves, Shelf{Items: items})
		}
	}
	if page.Title == "" && len(page.Songs) == 0 && len(page.Shelves) == 0 {
		return page, fmt.Errorf("halaman tidak ditemukan")
	}
	return page, nil
}

// parseHomeChips reads the category chips of the home feed.
func parseHomeChips(resp map[string]any) []Chip {
	var chips []Chip
	seen := map[string]bool{}
	for _, holder := range findAll(resp, "chips") {
		for _, c := range asSlice(holder) {
			cr := asMap(asMap(c)["chipCloudChipRenderer"])
			if cr == nil {
				continue
			}
			title := strings.TrimSpace(textOf(cr["text"]))
			if title == "" || seen[title] {
				continue
			}
			be := asMap(asMap(cr["navigationEndpoint"])["browseEndpoint"])
			params := asString(be["params"])
			if params == "" {
				params = asString(asMap(asMap(cr["onDeselectedCommand"])["browseEndpoint"])["params"])
			}
			seen[title] = true
			chips = append(chips, Chip{Title: title, Params: params})
		}
	}
	return chips
}

// parseNavButtons reads musicNavigationButtonRenderer buttons: the
// Explore shortcuts and the Moods & genres grid entries.
func parseNavButtons(holder any) []NavButton {
	var out []NavButton
	seen := map[string]bool{}
	for _, nb := range findAll(holder, "musicNavigationButtonRenderer") {
		m := asMap(nb)
		title := strings.TrimSpace(textOf(m["buttonText"]))
		if title == "" || seen[title] {
			continue
		}
		be := asMap(asMap(m["clickCommand"])["browseEndpoint"])
		seen[title] = true
		out = append(out, NavButton{Title: title, BrowseID: asString(be["browseId"]), Params: asString(be["params"])})
	}
	return out
}

// parseMoodsGenres reads the Moods & moments and Genres grids.
func parseMoodsGenres(resp map[string]any) []NavGroup {
	var groups []NavGroup
	for _, g := range findAll(resp, "gridRenderer") {
		gm := asMap(g)
		title := strings.TrimSpace(textOf(asMap(asMap(gm["header"])["gridHeaderRenderer"])["title"]))
		if title == "" {
			title = strings.TrimSpace(textOf(firstFind(gm, "gridHeaderRenderer")))
		}
		buttons := parseNavButtons(asSlice(gm["items"]))
		if len(buttons) == 0 {
			continue
		}
		groups = append(groups, NavGroup{Title: title, Buttons: buttons})
	}
	return groups
}

// parseLibraryRows reads the cards and rows of a library collection.
func parseLibraryRows(resp map[string]any) []RowItem {
	var rows []RowItem
	seen := map[string]bool{}
	add := func(r RowItem) {
		id := r.Kind + "|" + r.VideoID + "|" + r.BrowseID
		if seen[id] {
			return
		}
		seen[id] = true
		rows = append(rows, r)
	}
	for _, c := range findAll(resp, "musicTwoRowItemRenderer") {
		if r, ok := parseTwoRow(asMap(c)); ok {
			add(r)
		}
	}
	for _, c := range findAll(resp, "musicResponsiveListItemRenderer") {
		if r, ok := parseResponsiveRow(asMap(c)); ok {
			add(r)
		}
	}
	return rows
}

// parseQueueSongs reads the songs of a music/get_queue response: each
// queueData holds one playlistPanelVideoRenderer of the radio mix. The seed
// song and repeats are skipped; limit caps how many are kept.
func parseQueueSongs(resp map[string]any, seed string, limit int) []Song {
	seen := map[string]bool{seed: true}
	var songs []Song
	for _, q := range asSlice(resp["queueDatas"]) {
		content := asMap(asMap(q)["content"])
		r := asMap(content["playlistPanelVideoRenderer"])
		videoID := asString(r["videoId"])
		if videoID == "" || seen[videoID] {
			continue
		}
		seen[videoID] = true
		artists := strings.TrimSpace(textOf(r["shortBylineText"]))
		if artists == "" {
			artists = strings.TrimSpace(textOf(r["longBylineText"]))
			if i := strings.Index(artists, " • "); i >= 0 {
				artists = artists[:i]
			}
		}
		songs = append(songs, Song{
			VideoID:   videoID,
			Title:     strings.TrimSpace(textOf(r["title"])),
			Artists:   artists,
			Duration:  parseDuration(textOf(r["lengthText"])),
			Thumbnail: songThumb(videoID),
			UID:       videoID,
		})
		if limit > 0 && len(songs) >= limit {
			break
		}
	}
	return songs
}

// isAlbumKind tells whether a browse page subtitle names a release:
// "Album", "Single" or "EP".
func isAlbumKind(subtitle string) bool {
	kind, _, _ := strings.Cut(subtitle, " • ")
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "album", "single", "ep":
		return true
	}
	return false
}

// withArtist puts the artist after the page kind: "Album • 1987" and
// "Rick Astley" become "Album • Rick Astley • 1987".
func withArtist(subtitle, artist string) string {
	parts := strings.Split(subtitle, " • ")
	if len(parts) > 1 {
		parts = append(parts[:1], append([]string{artist}, parts[1:]...)...)
		return strings.Join(parts, " • ")
	}
	if subtitle == "" {
		return artist
	}
	return subtitle + " • " + artist
}

// appendUniqueShelves adds shelves whose title is not there yet.
func appendUniqueShelves(dst []Shelf, more []Shelf) []Shelf {
	seen := map[string]bool{}
	for _, sh := range dst {
		seen[strings.ToLower(sh.Title)] = true
	}
	for _, sh := range more {
		key := strings.ToLower(sh.Title)
		if sh.Title != "" && seen[key] {
			continue
		}
		seen[key] = true
		dst = append(dst, sh)
	}
	return dst
}

// parseTimedLyrics reads timedLyricsData lines of an Android Music lyrics
// browse response. Lines without cueRange get TimeMs -1, marking the set
// as unsynced.
func parseTimedLyrics(resp map[string]any) []LyricLine {
	repl := strings.NewReplacer("\r", " ", "\n", " ")
	for _, arr := range findAll(resp, "timedLyricsData") {
		var lines []LyricLine
		for _, e := range asSlice(arr) {
			m := asMap(e)
			text := strings.TrimSpace(repl.Replace(asString(m["lyricLine"])))
			if text == "" {
				continue
			}
			ms := int64(-1)
			if cue := asMap(m["cueRange"]); cue != nil {
				if v, ok := cue["startTimeMilliseconds"]; ok {
					ms = int64(numOf(v))
				}
			}
			lines = append(lines, LyricLine{Index: len(lines), TimeMs: ms, Text: text})
		}
		if len(lines) > 0 {
			return lines
		}
	}
	return nil
}

// rowToSong turns a song RowItem into a Song.
func rowToSong(r RowItem) Song {
	artists, album := splitSubtitle(r.Subtitle)
	return Song{
		VideoID: r.VideoID, Title: r.Title, Artists: artists, Album: album,
		Thumbnail: r.Thumbnail, Duration: r.Duration,
	}
}

// splitSubtitle reads "Artist • Album • 2021" style subtitles.
func splitSubtitle(sub string) (artists, album string) {
	var parts []string
	for _, p := range strings.Split(sub, " • ") {
		p = strings.TrimSpace(p)
		if p == "" || isViewCount(p) || parseDuration(p) > 0 {
			continue
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return "", ""
	}
	artists = parts[0]
	if len(parts) > 1 && !isYear(parts[1]) {
		album = parts[1]
	}
	return artists, album
}

func isYear(s string) bool {
	if len(s) != 4 {
		return false
	}
	_, err := strconv.Atoi(s)
	return err == nil
}

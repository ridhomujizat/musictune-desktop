package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Browser sign-in opens Google's login in a real Chromium-based browser
// (Chrome/Edge/Brave) with a profile of its own and no automation flags, so
// passkeys, Touch ID and 2FA work. The app watches the profile's session
// file; once the tab reaches YouTube Music it quits the browser for the
// user, then a short headless run of the same profile hands over the
// cookies over the DevTools protocol (Storage.getCookies), and the account
// is verified before it is saved.

type signInBrowser struct {
	Name string
	Path string
}

// browserSignInURL opens Google's sign-in flow and continues directly to
// YouTube Music once signed in, saving an extra "Sign in" click.
const browserSignInURL = "https://accounts.google.com/ServiceLogin?continue=https%3A%2F%2Fmusic.youtube.com%2F"

// findSignInBrowser returns the first Chromium-based browser installed that
// can run with a private profile and report its cookies over the DevTools
// protocol.
func findSignInBrowser() (signInBrowser, bool) {
	home := ""
	if h, err := os.UserHomeDir(); err == nil {
		home = h
	}
	type candidate struct{ name, path string }
	var list []candidate
	switch runtime.GOOS {
	case "darwin":
		for _, b := range []candidate{
			{"Chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"},
			{"Edge", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"},
			{"Brave", "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"},
			{"Chromium", "/Applications/Chromium.app/Contents/MacOS/Chromium"},
			{"Vivaldi", "/Applications/Vivaldi.app/Contents/MacOS/Vivaldi"},
		} {
			list = append(list, b)
			if home != "" {
				list = append(list, candidate{b.name, filepath.Join(home, "Applications", strings.TrimPrefix(b.path, "/Applications/"))})
			}
		}
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		pf := os.Getenv("ProgramFiles")
		pf86 := os.Getenv("ProgramFiles(x86)")
		add := func(name, rel string) {
			for _, base := range []string{local, pf, pf86} {
				if base != "" {
					list = append(list, candidate{name, filepath.Join(base, filepath.FromSlash(rel))})
				}
			}
		}
		add("Chrome", "Google/Chrome/Application/chrome.exe")
		add("Edge", "Microsoft/Edge/Application/msedge.exe")
		add("Brave", "BraveSoftware/Brave-Browser/Application/brave.exe")
		add("Vivaldi", "Vivaldi/Application/vivaldi.exe")
	default: // linux and the rest
		for _, b := range []candidate{
			{"Chrome", "/usr/bin/google-chrome"},
			{"Chrome", "/usr/bin/google-chrome-stable"},
			{"Chromium", "/usr/bin/chromium"},
			{"Chromium", "/usr/bin/chromium-browser"},
			{"Chromium", "/snap/bin/chromium"},
			{"Edge", "/usr/bin/microsoft-edge"},
			{"Edge", "/usr/bin/microsoft-edge-stable"},
			{"Brave", "/usr/bin/brave-browser"},
			{"Brave", "/usr/bin/brave"},
		} {
			list = append(list, b)
		}
	}
	for _, c := range list {
		if st, err := os.Stat(c.path); err == nil && !st.IsDir() {
			return signInBrowser{Name: c.name, Path: c.path}, true
		}
	}
	return signInBrowser{}, false
}

// startBrowserLogin opens the sign-in browser, or falls back to the app's
// webview window when no Chromium browser is installed.
func (a *app) startBrowserLogin() {
	if a.browserWaiting.Peek() {
		return
	}
	browser, ok := findSignInBrowser()
	if !ok {
		a.openGoogleLogin()
		return
	}
	a.loginErr.Set("")
	a.browserName.Set(browser.Name)
	a.browserPhase.Set("signin")
	a.browserWaiting.Set(true)
	ctx, cancel := context.WithCancel(context.Background())
	a.browserMu.Lock()
	if a.browserCancel != nil {
		a.browserCancel()
	}
	a.browserCancel = cancel
	a.browserMu.Unlock()
	go a.runBrowserLogin(ctx, cancel, browser)
}

// cancelBrowserLogin stops a browser sign-in in progress.
func (a *app) cancelBrowserLogin() {
	a.browserMu.Lock()
	cancel := a.browserCancel
	a.browserCancel = nil
	a.browserMu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.browserWaiting.Set(false)
	a.browserPhase.Set("")
	a.browserName.Set("")
}

func (a *app) browserLoginFailed(err error) {
	a.post(func() {
		a.browserWaiting.Set(false)
		a.browserPhase.Set("")
		a.browserName.Set("")
		a.browserMu.Lock()
		a.browserCancel = nil
		a.browserMu.Unlock()
		if errors.Is(err, context.Canceled) {
			return
		}
		a.loginErr.Set(err.Error())
	})
}

func verifyYouTubeCookie(ctx context.Context, cookie string) (AccountInfo, error) {
	probe := NewInnerTube()
	probe.SetCookie(cookie)
	return probe.Account(ctx)
}

// signInFinished reports whether the sign-in browser has a tab that reached
// YouTube Music, i.e. Google sent the user back signed in. Chrome keeps the
// navigation URLs in plaintext session files under Default/Sessions and
// writes them within a few seconds, so this needs no DevTools port. (A
// DevTools port marks every page as automated — navigator.webdriver is true —
// and Google then refuses the sign-in and passkeys.)
func signInFinished(profile string) bool {
	files, _ := filepath.Glob(filepath.Join(profile, "Default", "Sessions", "Session_*"))
	for _, f := range files {
		if raw, err := os.ReadFile(f); err == nil && sessionReachedMusic(raw) {
			return true
		}
	}
	return false
}

// sessionReachedMusic finds a stored navigation URL on music.youtube.com.
// Session files store URLs length-prefixed (little-endian uint32), which
// tells a visited URL apart from the copy inside Google's ?continue=.
func sessionReachedMusic(raw []byte) bool {
	needle := []byte("https://music.youtube.com")
	for i := 0; i < len(raw); {
		j := bytes.Index(raw[i:], needle)
		if j < 0 {
			return false
		}
		k := i + j
		if k >= 4 {
			n := int(binary.LittleEndian.Uint32(raw[k-4 : k]))
			if n >= len(needle) && n < 1<<16 && k+n <= len(raw) {
				return true
			}
		}
		i = k + len(needle)
	}
	return false
}

// quitBrowser asks the sign-in browser to quit cleanly, so it writes its
// cookies to disk before exiting.
func quitBrowser(p *os.Process) {
	if runtime.GOOS == "windows" {
		_ = exec.Command("taskkill", "/PID", strconv.Itoa(p.Pid), "/T").Run()
		return
	}
	_ = p.Signal(syscall.SIGTERM)
}

// signInProfile is where the sign-in browser keeps its profile: in the
// app's data, so the session can be renewed from it later, as a browser
// renews its own; a temporary one when the app has no data folder.
func (a *app) signInProfile() (string, error) {
	if a.store != nil && a.store.dir != "" {
		dir := filepath.Join(a.store.dir, "signin-profile")
		return dir, os.MkdirAll(dir, 0o700)
	}
	return os.MkdirTemp("", "archivetune-signin-*")
}

// removeSignInProfile deletes the kept sign-in profile, on sign-out.
func (a *app) removeSignInProfile() {
	if a.store == nil || a.store.dir == "" {
		return
	}
	a.profileMu.Lock()
	defer a.profileMu.Unlock()
	removeProfile(filepath.Join(a.store.dir, "signin-profile"))
}

func removeProfile(dir string) {
	// Give Chromium helpers a moment to release files.
	for i := 0; i < 6; i++ {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func (a *app) runBrowserLogin(ctx context.Context, cancel context.CancelFunc, browser signInBrowser) {
	defer cancel()
	a.profileMu.Lock()
	defer a.profileMu.Unlock()
	profile, err := a.signInProfile()
	if err != nil {
		a.browserLoginFailed(err)
		return
	}
	// Every sign-in starts from an empty profile.
	removeProfile(profile)
	if err := os.MkdirAll(profile, 0o700); err != nil {
		a.browserLoginFailed(err)
		return
	}
	ok := false
	defer func() {
		if !ok {
			removeProfile(profile)
		}
	}()

	// Pass 1: the ordinary browser in a fresh profile, with no DevTools or
	// automation flags, so Google treats it as a normal browser and
	// passkeys, Touch ID and 2FA work. Device-bound sessions are off, so
	// the cookies keep working outside this browser.
	signIn := exec.CommandContext(ctx, browser.Path,
		"--user-data-dir="+profile,
		"--disable-features="+unboundSessionFeatures,
		"--disable-background-mode",
		"--disable-sync",
		"--no-first-run",
		"--no-default-browser-check",
		"--new-window",
		browserSignInURL,
	)
	if err := signIn.Start(); err != nil {
		a.browserLoginFailed(fmt.Errorf("tidak bisa membuka %s: %w", browser.Name, err))
		return
	}
	exited := make(chan struct{})
	go func() {
		_ = signIn.Wait()
		close(exited)
	}()

	// Wait until the tab lands on YouTube Music (signed in), then close the
	// browser for the user. Closing it by hand works too.
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	var closeAt time.Time
	closing := false
wait:
	for {
		select {
		case <-ctx.Done():
			<-exited
			a.browserLoginFailed(ctx.Err())
			return
		case <-exited:
			break wait
		case <-tick.C:
			switch {
			case closeAt.IsZero():
				if signInFinished(profile) {
					// Let the sign-in redirects set their cookies first.
					closeAt = time.Now().Add(600 * time.Millisecond)
					a.post(func() {
						if a.browserWaiting.Peek() {
							a.browserPhase.Set("reading")
						}
					})
				}
			case !closing && time.Now().After(closeAt):
				closing = true
				quitBrowser(signIn.Process)
				go func() {
					select {
					case <-exited:
					case <-time.After(8 * time.Second):
						_ = signIn.Process.Kill()
					}
				}()
			}
		}
	}
	if ctx.Err() != nil {
		a.browserLoginFailed(ctx.Err())
		return
	}

	// Pass 2: the same profile, headless, reads the cookies over DevTools.
	ok = a.readCookiesHeadless(ctx, browser, profile)
}

// unboundSessionFeatures are the browser features that bind a Google
// session to the browser that made it; with them on, the cookies the app
// takes stop working within hours.
const unboundSessionFeatures = "EnableBoundSessionCredentials,DeviceBoundSessions"

// headlessCookies runs the browser headless on profile, opening page, and
// returns the profile's YouTube cookie: the first complete one accept takes
// (any complete one when accept is nil), polling until wait runs out.
func headlessCookies(ctx context.Context, browser signInBrowser, profile, page string, accept func(string) bool, wait time.Duration) (string, bool, error) {
	portFile := filepath.Join(profile, "DevToolsActivePort")
	_ = os.Remove(portFile)
	cmd := exec.CommandContext(ctx, browser.Path,
		"--user-data-dir="+profile,
		"--headless=new",
		"--disable-background-mode",
		"--disable-extensions",
		"--disable-sync",
		"--remote-debugging-port=0",
		"--remote-debugging-address=127.0.0.1",
		"--remote-allow-origins=*",
		"--no-first-run",
		"--no-default-browser-check",
		page,
	)
	if err := cmd.Start(); err != nil {
		return "", false, fmt.Errorf("tidak bisa menjalankan %s: %w", browser.Name, err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	exited := false
	defer func() {
		if !exited {
			_ = cmd.Process.Kill()
			<-done
		}
	}()

	wsURL, err := waitDevToolsEndpoint(ctx, portFile, done)
	if err != nil {
		return "", false, err
	}
	sock, err := dialCDP(ctx, wsURL)
	if err != nil {
		return "", false, err
	}
	defer sock.Close()
	stopClose := context.AfterFunc(ctx, sock.Close)
	defer stopClose()

	interval := 500 * time.Millisecond
	if accept != nil {
		interval = 2 * time.Second
	}
	deadline := time.Now().Add(wait)
	var cookie string
	accepted := false
	tried := ""
	for {
		if cookies, cerr := cdpGetCookies(sock); cerr == nil {
			if c := cookieHeaderFromCDPCookies(cookies); hasCompleteLoginCookie(c) {
				cookie = c
				if accept == nil {
					accepted = true
				} else if c != tried {
					tried = c
					accepted = accept(c)
				}
				if accepted {
					break
				}
			}
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return "", false, ctx.Err()
		case <-time.After(interval):
		}
	}
	cdpCloseBrowser(sock)
	sock.Close()
	select {
	case <-done:
		exited = true
	case <-time.After(3 * time.Second):
	}
	return cookie, accepted, nil
}

// readCookiesHeadless reads the cookies the sign-in left in profile and
// signs the app in with them; it reports whether it did.
func (a *app) readCookiesHeadless(ctx context.Context, browser signInBrowser, profile string) bool {
	a.post(func() {
		if a.browserWaiting.Peek() {
			a.browserPhase.Set("reading")
		}
	})
	cookie, _, err := headlessCookies(ctx, browser, profile, "about:blank", nil, 7500*time.Millisecond)
	if err != nil {
		a.browserLoginFailed(err)
		return false
	}
	if !hasCompleteLoginCookie(cookie) {
		a.browserLoginFailed(fmt.Errorf("belum ada sesi YouTube Music yang login di %s. Coba lagi dan selesaikan login Google sampai halaman YouTube Music terbuka", browser.Name))
		return false
	}

	vctx, vcancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer vcancel()
	info, ierr := verifyYouTubeCookie(vctx, cookie)
	expired := errors.Is(ierr, errNotSignedIn)
	if strings.TrimSpace(info.Name) == "" {
		info.Name = "Akun YouTube Music"
	}
	a.post(func() {
		a.finishBrowserLogin(cookie, info)
		a.sessionExpired.Set(expired)
	})
	return true
}

// renewSession takes fresh cookies from the kept sign-in profile: the
// browser opens YouTube Music headless, where Google renews the session
// as it does for any browser, and the app uses the cookies once YouTube
// takes them again. Nothing shows; no sign-in is asked.
func (a *app) renewSession(ctx context.Context) (string, AccountInfo, error) {
	if a.store == nil || a.store.dir == "" {
		return "", AccountInfo{}, errors.New("tidak ada profil login tersimpan")
	}
	profile := filepath.Join(a.store.dir, "signin-profile")
	if _, err := os.Stat(filepath.Join(profile, "Default", "Cookies")); err != nil {
		return "", AccountInfo{}, errors.New("tidak ada profil login tersimpan")
	}
	browser, found := findSignInBrowser()
	if !found {
		return "", AccountInfo{}, errors.New("browser login tidak ditemukan")
	}
	if !a.profileMu.TryLock() {
		return "", AccountInfo{}, errors.New("profil login sedang dipakai")
	}
	defer a.profileMu.Unlock()
	var info AccountInfo
	accept := func(c string) bool {
		vctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		got, err := verifyYouTubeCookie(vctx, c)
		if err != nil {
			return false
		}
		info = got
		return true
	}
	cookie, ok, err := headlessCookies(ctx, browser, profile, "https://music.youtube.com/", accept, 30*time.Second)
	if err != nil {
		return "", AccountInfo{}, err
	}
	if !ok {
		return "", AccountInfo{}, errNotSignedIn
	}
	return cookie, info, nil
}

// finishBrowserLogin stores the session the browser signed in with.
func (a *app) finishBrowserLogin(cookie string, info AccountInfo) {
	a.browserWaiting.Set(false)
	a.browserPhase.Set("")
	a.browserName.Set("")
	a.browserMu.Lock()
	a.browserCancel = nil
	a.browserMu.Unlock()
	if a.loginWin != nil && !a.loginWin.IsDestroyed() {
		a.loginWin.Close()
	}
	if a.it != nil {
		a.it.SetCookie(cookie)
	}
	a.cookie.Set(cookie)
	a.cookieDraft.Set("")
	a.loggedIn.Set(true)
	a.accountName.Set(info.Name)
	a.accountEmail.Set(info.Email)
	a.accountAvatar.Set(info.Thumbnail)
	a.loginErr.Set("")
	a.loginBusy.Set(false)
	a.persist()
	a.authChanged()
}

// waitDevToolsEndpoint waits for the browser to write its
// DevToolsActivePort file ("<port>\n<ws path>") and returns the socket URL.
func waitDevToolsEndpoint(ctx context.Context, portFile string, done <-chan struct{}) (string, error) {
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-done:
			return "", fmt.Errorf("browser berhenti sebelum membuka DevTools")
		default:
		}
		if raw, err := os.ReadFile(portFile); err == nil {
			lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
			if len(lines) >= 2 {
				port := strings.TrimSpace(lines[0])
				path := strings.TrimSpace(lines[1])
				if port != "" && strings.HasPrefix(path, "/") {
					return "ws://127.0.0.1:" + port + path, nil
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", fmt.Errorf("browser tidak membuka DevTools (DevToolsActivePort tidak muncul)")
}

// ---- Minimal WebSocket client for the browser's DevTools protocol ----

type cdpSocket struct {
	conn   net.Conn
	br     *bufio.Reader
	wmu    sync.Mutex
	nextID int
}

func dialCDP(ctx context.Context, wsURL string) (*cdpSocket, error) {
	u, err := url.Parse(wsURL)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		conn.Close()
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(keyBytes)
	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	handshake := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", path, u.Host, key)
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte(handshake)); err != nil {
		conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	status, err := br.ReadString('\n')
	if err != nil {
		conn.Close()
		return nil, err
	}
	if !strings.Contains(status, " 101 ") {
		conn.Close()
		return nil, fmt.Errorf("DevTools menolak koneksi: %s", strings.TrimSpace(status))
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			conn.Close()
			return nil, err
		}
		if strings.TrimSpace(line) == "" {
			break
		}
	}
	_ = conn.SetDeadline(time.Time{})
	return &cdpSocket{conn: conn, br: br}, nil
}

func (c *cdpSocket) writeFrame(opcode byte, payload []byte) error {
	var hdr []byte
	hdr = append(hdr, 0x80|opcode)
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n < 65536:
		hdr = append(hdr, 0x80|126, byte(n>>8), byte(n))
	default:
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(n))
		hdr = append(hdr, 0x80|127)
		hdr = append(hdr, b[:]...)
	}
	mask := make([]byte, 4)
	if _, err := rand.Read(mask); err != nil {
		return err
	}
	hdr = append(hdr, mask...)
	masked := make([]byte, n)
	for i := range payload {
		masked[i] = payload[i] ^ mask[i%4]
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := c.conn.Write(append(hdr, masked...))
	return err
}

func (c *cdpSocket) readFrame() (byte, bool, []byte, error) {
	_ = c.conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	var head [2]byte
	if _, err := io.ReadFull(c.br, head[:]); err != nil {
		return 0, false, nil, err
	}
	fin := head[0]&0x80 != 0
	op := head[0] & 0x0f
	masked := head[1]&0x80 != 0
	n := int64(head[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		if _, err := io.ReadFull(c.br, b[:]); err != nil {
			return 0, false, nil, err
		}
		n = int64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err := io.ReadFull(c.br, b[:]); err != nil {
			return 0, false, nil, err
		}
		n = int64(binary.BigEndian.Uint64(b[:]))
	}
	if n < 0 || n > 64<<20 {
		return 0, false, nil, fmt.Errorf("frame DevTools terlalu besar")
	}
	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
			return 0, false, nil, err
		}
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(c.br, payload); err != nil {
		return 0, false, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}
	return op, fin, payload, nil
}

func (c *cdpSocket) readText() ([]byte, error) {
	var total []byte
	for {
		op, fin, payload, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		switch op {
		case 0x9: // ping
			_ = c.writeFrame(0xA, payload)
		case 0xA: // pong
		case 0x8: // close
			return nil, io.EOF
		case 0x1, 0x2, 0x0:
			total = append(total, payload...)
			if fin {
				return total, nil
			}
		}
	}
}

// call sends one DevTools command with a unique ID and waits for its reply,
// skipping events sent on the same socket.
func (c *cdpSocket) call(method string, params any) (map[string]any, error) {
	c.wmu.Lock()
	c.nextID++
	id := c.nextID
	c.wmu.Unlock()
	msg := map[string]any{"id": id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	if err := c.writeFrame(0x1, raw); err != nil {
		return nil, err
	}
	for {
		data, err := c.readText()
		if err != nil {
			return nil, err
		}
		var out map[string]any
		if err := json.Unmarshal(data, &out); err != nil {
			continue
		}
		got, ok := out["id"]
		if !ok || int(numOf(got)) != id {
			continue
		}
		if e := asMap(out["error"]); e != nil {
			return nil, fmt.Errorf("DevTools %s: %s", method, asString(e["message"]))
		}
		return out, nil
	}
}

func (c *cdpSocket) Close() {
	_ = c.conn.Close()
}

func cdpGetCookies(c *cdpSocket) ([]any, error) {
	out, err := c.call("Storage.getCookies", nil)
	if err != nil {
		return nil, err
	}
	return asSlice(asMap(out["result"])["cookies"]), nil
}

func cdpCloseBrowser(c *cdpSocket) {
	_, _ = c.call("Browser.close", nil)
}

// cookieHeaderFromCDPCookies joins the YouTube cookies of a DevTools
// Storage.getCookies reply into a Cookie header, as ArchiveTune merges its
// WebView's cookies and BitChord reads Chrome's.
func cookieHeaderFromCDPCookies(cookies []any) string {
	var order []string
	jar := map[string]string{}
	for _, raw := range cookies {
		m := asMap(raw)
		domain := strings.TrimPrefix(asString(m["domain"]), ".")
		if domain != "youtube.com" && !strings.HasSuffix(domain, ".youtube.com") {
			continue
		}
		name := asString(m["name"])
		value := asString(m["value"])
		if name == "" || value == "" {
			continue
		}
		if _, ok := jar[name]; !ok {
			order = append(order, name)
		}
		jar[name] = value
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		parts = append(parts, name+"="+jar[name])
	}
	return strings.Join(parts, "; ")
}

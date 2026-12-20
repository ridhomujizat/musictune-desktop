package main

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// googleLoginURL is where ArchiveTune's login WebView starts: the Google
// sign-in page, continuing to YouTube Music once signed in.
const googleLoginURL = "https://accounts.google.com/ServiceLogin?continue=https%3A%2F%2Fmusic.youtube.com"

// loginSession is the window where the user signs in to Google. When its
// page lands on YouTube with the login cookies set, the app takes the
// account from them and closes the window.
type loginSession struct {
	app  *app
	win  *mygo.Window
	page *mygo.Page

	mu        sync.Mutex
	gen       int
	lastTry   string
	verifying bool
	done      bool
	offs      []func()
}

// openGoogleLogin opens the Google sign-in window, or focuses the one
// already open.
func (a *app) openGoogleLogin() {
	if a.loginWin != nil && !a.loginWin.IsDestroyed() {
		a.loginWin.Focus()
		return
	}
	a.loginErr.Set("")
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "Masuk ke YouTube Music",
		Width:     520,
		Height:    780,
		MinWidth:  400,
		MinHeight: 520,
		URL:       googleLoginURL,
		// A full Safari user agent: Google serves its standard sign-in
		// flow (with "Try another way") rather than the sparse webview
		// one. Passkeys still cannot run inside WKWebView.
		Page: mygo.PageOptions{
			UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15",
		},
	})
	s := &loginSession{app: a, win: win, page: win.Page()}
	a.loginWin = win
	a.loginSession = s
	s.offs = append(s.offs,
		s.page.OnDidNavigate(func(u string) { s.onLocation(u) }),
		s.page.OnDidFinishLoad(func() { s.onLocation(s.page.URL()) }),
	)
	win.OnClosed(func() {
		s.stop()
		if a.loginWin == win {
			a.loginWin = nil
			a.loginSession = nil
		}
	})
	s.onLocation(s.page.URL())
}

func (s *loginSession) stop() {
	s.mu.Lock()
	s.gen++
	s.done = true
	offs := s.offs
	s.offs = nil
	s.mu.Unlock()
	for _, off := range offs {
		if off != nil {
			off()
		}
	}
}

// onLocation starts watching for YouTube's login cookies once the window
// lands on a YouTube page (after Google sign-in).
func (s *loginSession) onLocation(rawURL string) {
	if !isYouTubeHost(rawURL) {
		return
	}
	s.mu.Lock()
	if s.done || s.verifying {
		s.mu.Unlock()
		return
	}
	s.gen++
	gen := s.gen
	s.mu.Unlock()
	go s.poll(gen)
}

func (s *loginSession) poll(gen int) {
	for attempt := 0; attempt < 40; attempt++ {
		s.mu.Lock()
		alive := s.gen == gen && !s.done
		s.mu.Unlock()
		if !alive || s.win.IsDestroyed() {
			return
		}
		s.tryCapture()
		time.Sleep(800 * time.Millisecond)
	}
}

// tryCapture reads the browser's YouTube cookies and, once they hold a
// complete login, verifies them with the account menu in the background.
func (s *loginSession) tryCapture() {
	cookie := youtubeCookieHeader()
	if !hasCompleteLoginCookie(cookie) {
		return
	}
	s.mu.Lock()
	if s.verifying || s.done || cookie == s.lastTry {
		s.mu.Unlock()
		return
	}
	s.lastTry = cookie
	s.verifying = true
	s.mu.Unlock()
	s.app.post(func() {
		s.app.loginErr.Set("")
		s.app.loginBusy.Set(true)
	})
	go s.verify(cookie)
}

func (s *loginSession) verify(cookie string) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	probe := NewInnerTube()
	probe.SetCookie(cookie)
	info, err := probe.Account(ctx)
	if err != nil {
		s.mu.Lock()
		s.verifying = false
		done := s.done
		s.mu.Unlock()
		if !done {
			s.app.post(func() {
				s.app.loginBusy.Set(false)
				if s.app.loginErr.Peek() == "" {
					s.app.loginErr.Set(err.Error())
				}
			})
		}
		return
	}
	s.app.post(func() { s.app.finishWebLogin(s, cookie, info) })
}

// finishWebLogin stores the account the browser signed in as.
func (a *app) finishWebLogin(s *loginSession, cookie string, info AccountInfo) {
	if a.it != nil {
		a.it.SetCookie(cookie)
	}
	a.cookie.Set(cookie)
	a.loggedIn.Set(true)
	a.sessionExpired.Set(false)
	a.accountName.Set(info.Name)
	a.accountEmail.Set(info.Email)
	a.accountAvatar.Set(info.Thumbnail)
	a.loginErr.Set("")
	a.loginBusy.Set(false)
	a.persist()
	a.authChanged()
	s.finish()
}

// finish closes the login window once the account is in.
func (s *loginSession) finish() {
	s.mu.Lock()
	s.done = true
	s.gen++
	s.mu.Unlock()
	if !s.win.IsDestroyed() {
		s.win.Close()
	}
}

// youtubeCookieHeader joins the cookies YouTube's pages hold (HttpOnly
// ones included) into a Cookie header, as ArchiveTune merges them from
// its WebView's CookieManager.
func youtubeCookieHeader() string {
	cookies, err := mygo.Cookies.List(mygo.CookieFilter{Domain: "youtube.com"})
	if err != nil {
		return ""
	}
	seen := map[string]bool{}
	var parts []string
	for _, c := range cookies {
		if c.Name == "" || c.Value == "" || seen[c.Name] {
			continue
		}
		seen[c.Name] = true
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

// hasCompleteLoginCookie reports whether a cookie string signs YouTube
// in: LOGIN_INFO and one of the SAPISID cookies.
func hasCompleteLoginCookie(cookie string) bool {
	values := map[string]string{}
	for _, part := range strings.Split(cookie, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 {
			values[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		}
	}
	if values["LOGIN_INFO"] == "" {
		return false
	}
	for _, name := range []string{"SAPISID", "__Secure-3PAPISID", "__Secure-1PAPISID"} {
		if values[name] != "" {
			return true
		}
	}
	return false
}

func isYouTubeHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "youtube.com" || strings.HasSuffix(host, ".youtube.com")
}

// clearYouTubeCookies removes YouTube's cookies from the app's webview
// session, so the next login starts signed out.
func clearYouTubeCookies() {
	cookies, err := mygo.Cookies.List(mygo.CookieFilter{Domain: "youtube.com"})
	if err != nil {
		return
	}
	for _, c := range cookies {
		_ = mygo.Cookies.Delete(mygo.Cookie{Name: c.Name, Domain: c.Domain, Path: c.Path})
	}
}

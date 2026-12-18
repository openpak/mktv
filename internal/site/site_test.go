package site

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	hlJSON  = `{"total":1,"offset":0,"limit":6,"items":[{"id":7,"owner":"1800000005","name":"Wild one","size":2048,"data_type":1,"tags":["a"],"thumbnail":8,"created":"2026-10-30T12:00:00Z","updated":"2026-10-30T12:00:00Z"}]}`
	hl2JSON = `{"id":7,"owner":"1800000005","name":"Wild one","size":2048,"data_type":1,"tags":[],"thumbnail":8,"youtube_id":"dQw4w9WgXcQ","created":"2026-10-30T12:00:00Z","updated":"2026-10-30T12:00:00Z"}`
)

// fakeAPI answers like the mario-kart-8 read API.
func fakeAPI(t *testing.T) *httptest.Server { return fakeGameAPI(t, "/api/v1", "") }

// fakeGameAPI serves the contract under prefix; with a key it refuses requests without the header.
func fakeGameAPI(t *testing.T, prefix, key string) *httptest.Server {
	t.Helper()
	inner := http.NewServeMux()
	mux := http.NewServeMux()
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key != "" && r.Header.Get("X-WFC-Internal-Key") != key {
			w.WriteHeader(403)
			return
		}
		inner.ServeHTTP(w, r)
	}))
	_ = mux
	j := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(body)) }
	}
	inner.HandleFunc(prefix+"/mktv", j(hlJSON))
	inner.HandleFunc(prefix+"/objects/7", j(hl2JSON))
	inner.HandleFunc(prefix+"/objects/9", j(strings.Replace(hl2JSON, `"youtube_id":"dQw4w9WgXcQ"`, `"youtube_id":"\"><script>"`, 1)))
	inner.HandleFunc(prefix+"/objects/10", j(strings.Replace(hl2JSON, `"youtube_id":"dQw4w9WgXcQ",`, ``, 1)))
	inner.HandleFunc(prefix+"/objects/8/body", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("\x89PNG"))
	})
	inner.HandleFunc(prefix+"/courses", j(`{"items":[{"course":4,"ranked":2,"ghosts":1}]}`))
	inner.HandleFunc(prefix+"/courses/4/rankings", j(`{"total":2,"offset":0,"limit":20,"items":[{"rank":1,"player":"1800000005","time_ms":80000,"time":"1:20.000","updated":"2026-10-30T12:00:00Z"},{"rank":2,"player":"1800000006","time_ms":90000,"time":"1:30.000","updated":"2026-10-30T12:00:00Z"}]}`))
	inner.HandleFunc(prefix+"/courses/4/ghosts", j(`{"total":1,"offset":0,"limit":10,"items":[{"id":3,"owner":"1800000006","size":900,"data_type":4,"time":"1:30.000","tags":[],"created":"2026-10-30T12:00:00Z","updated":"2026-10-30T12:00:00Z"}]}`))
	inner.HandleFunc(prefix+"/users/8899001122/rankings", j(`{"players":["1800000005","123"],"items":[{"course":4,"rank":1,"of":2,"time":"1:20.000"},{"course":4,"rank":2,"of":2,"time":"1:21.000"}]}`))
	inner.HandleFunc(prefix+"/players/{pid}/rankings", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("pid") {
		case "1800000005", "12297829382472990721":
			w.Write([]byte(`{"items":[{"course":4,"rank":1,"of":2,"time":"1:20.000"}]}`))
		default:
			w.Write([]byte(`{"items":[]}`))
		}
	})
	inner.HandleFunc(prefix+"/objects/3/body", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<script>GHOST"))
	})
	if prefix == "/api/mkw/v1" {
		inner.HandleFunc(prefix+"/tournaments", j(`{"total":1,"offset":0,"limit":5,"items":[{"id":20000,"ranked":2,"best_ms":80000,"best":"1:20.000","updated":"2026-10-30T12:00:00Z"}]}`))
		inner.HandleFunc(prefix+"/tournaments/20000", j(`{"id":20000,"ranked":2,"best_ms":80000,"best":"1:20.000","updated":"2026-10-30T12:00:00Z","rankings":[{"rank":1,"player":"1800000005","name":"Mario","time_ms":80000,"time":"1:20.000","updated":"2026-10-30T12:00:00Z"}]}`))
	} else {
		inner.HandleFunc(prefix+"/tournaments", j(`{"total":1,"offset":0,"limit":5,"items":[{"id":20000,"owner":"1800000005","name":"Cup <b>","community_code":"111122223333","participants":2,"season":1,"created":"2026-10-30T12:00:00Z"}]}`))
		inner.HandleFunc(prefix+"/tournaments/20000", j(`{"id":20000,"owner":"1800000005","name":"Cup","community_code":"111122223333","participants":2,"season":2,"created":"2026-10-30T12:00:00Z","scores":[{"rank":1,"player":"1800000006","score":30,"updated":"2026-10-30T12:00:00Z"}]}`))
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

const mkwKey = "k-test-key"

func testConfig(t *testing.T) Config {
	t.Helper()
	return Config{Addr: ":0", APIURL: fakeAPI(t).URL, MK8DURL: fakeAPI(t).URL, MK7URL: fakeAPI(t).URL,
		MKWURL: fakeGameAPI(t, "/api/mkw/v1", mkwKey).URL, MKWKey: mkwKey, CoursesFiles: map[string]string{}}
}

func newSite(t *testing.T, core string) *Site {
	t.Helper()
	cfg := testConfig(t)
	cfg.PublicURL = "https://mktv.test"
	cfg.OpenPakURL = "https://openpak.org"
	cfg.CoreURL = core
	cfg.SessionKey = strings.Repeat("k", 32)
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.pub.base = "http://127.0.0.1:1" // never the live openpak.org rankings API: tests answer from the fake game API
	return s
}

func do(s http.Handler, method, path string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var r *http.Request
	if form != nil {
		r = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestPages(t *testing.T) {
	s := newSite(t, "")
	for path, want := range map[string]string{
		"/":                  "Mario Kart 8 Deluxe",
		"/mk8":               "Wild one",
		"/highlights":        "Wild one",
		"/courses":           "Course 4",
		"/courses/4":         "1:30.000",
		"/tournaments":       "Cup &lt;b&gt;", // escaped
		"/tournaments/20000": "Leaderboard",
		"/about":             "Nothing outside the game can play it",
		"/healthz":           "ok mktv",
	} {
		w := do(s, "GET", path, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d, missing %q", path, w.Code, want)
		}
	}
}

func TestShellMatchesOpenPak(t *testing.T) {
	body := do(newSite(t, ""), "GET", "/", nil).Body.String()
	for _, want := range []string{`class="top"`, `href="https://openpak.org/"`, `class="site-foot"`, `https://openpak.org/privacy`, `/static/base.css`, `<a href="https://openpak.org/">Part of the OpenPak network</a>`} {
		if !strings.Contains(body, want) {
			t.Errorf("shell lacks %q", want)
		}
	}
}

func TestYouTubeSlot(t *testing.T) {
	s := newSite(t, "")
	with := do(s, "GET", "/highlights/7", nil).Body.String()
	if !strings.Contains(with, `src="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ"`) {
		t.Error("a stored id must embed")
	}
	if strings.Contains(with, "cannot be played in a browser") {
		t.Error("with a video the replay caveat is not needed")
	}
	without := do(s, "GET", "/highlights/10", nil).Body.String()
	if strings.Contains(without, "<iframe") || !strings.Contains(without, "/media/8") {
		t.Error("no id: no iframe, thumbnail instead")
	}
	bad := do(s, "GET", "/highlights/9", nil).Body.String()
	if strings.Contains(bad, "<iframe") || strings.Contains(bad, "<script>") {
		t.Error("a malformed id must never reach the page")
	}
}

func TestMediaAndNotFound(t *testing.T) {
	s := newSite(t, "")
	w := do(s, "GET", "/media/8", nil)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("media: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	for _, p := range []string{"/media/99", "/media/x", "/highlights/x", "/courses/abc", "/mk8d/highlights", "/mkw/tournaments/1", "/mkw/tournaments/32768", "/mkw/media/99", "/tournaments/1?season=0", "/nope"} {
		if c := do(s, "GET", p, nil).Code; c != 404 {
			t.Errorf("%s: %d", p, c)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := do(newSite(t, ""), "GET", "/", nil).Header()
	if !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers: %v", h)
	}
}

func TestUpstreamDown(t *testing.T) {
	s := newSite(t, "")
	s.games[0].api.base = "http://127.0.0.1:1"
	w := do(s, "GET", "/mk8", nil)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "Mario Kart 8 is not answering right now") || strings.Contains(w.Body.String(), "127.0.0.1") {
		t.Fatalf("code %d %s", w.Code, w.Body)
	}
	if c := do(s, "GET", "/", nil).Code; c != 200 {
		t.Fatalf("the home page must not depend on a game server: %d", c)
	}
	if c := do(s, "GET", "/mk7", nil).Code; c != 200 {
		t.Fatalf("one game being down must not take another down: %d", c)
	}
}

// fakeSSO stands in for openpak.org's /internal/sso/token. It checks the client credentials and
// the PKCE verifier like the real one and records what it was asked.
type fakeSSO struct {
	srv       *httptest.Server
	calls     int
	form      url.Values
	challenge string // set by the test from the authorize redirect
	pid       string // JSON for wiiu_pid
	extra     string // more JSON members, e.g. `,"switch_pid":"123"`
	fail      bool
}

func newFakeSSO(t *testing.T) *fakeSSO {
	t.Helper()
	f := &fakeSSO{pid: "1800000005"}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		_ = r.ParseForm()
		f.form = r.PostForm
		id, secret, _ := r.BasicAuth()
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if r.URL.Path != "/internal/sso/token" || r.Method != "POST" || id != "openkart" || secret != "s3cret" ||
			r.PostFormValue("code") != "good" || base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge || f.fail {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		fmt.Fprintf(w, `{"account_id":"acc-1","display_name":"Mario","wiiu_pid":%s%s}`, f.pid, f.extra)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func newSSOSite(t *testing.T, f *fakeSSO) *Site {
	t.Helper()
	cfg := testConfig(t)
	cfg.PublicURL, cfg.OpenPakURL = "https://mktv.test", "https://openpak.org"
	cfg.CoreURL, cfg.SSOSecret, cfg.SessionKey = f.srv.URL, "s3cret", strings.Repeat("k", 32)
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.pub.base = "http://127.0.0.1:1" // never the live openpak.org rankings API: tests answer from the fake game API
	return s
}

// startLogin runs /auth/login and returns the authorize URL and the flow cookie.
func startLogin(t *testing.T, s *Site, f *fakeSSO, target string) (*url.URL, *http.Cookie) {
	t.Helper()
	w := do(s, "GET", target, nil)
	if w.Code != 302 {
		t.Fatalf("login: %d", w.Code)
	}
	u, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	f.challenge = u.Query().Get("code_challenge")
	cs := w.Result().Cookies()
	if len(cs) != 1 {
		t.Fatalf("cookies: %v", cs)
	}
	return u, cs[0]
}

func TestSignInOff(t *testing.T) {
	s := newSite(t, "")
	for _, tc := range []struct{ method, path string }{
		{"GET", "/auth/login"},
		{"GET", "/auth/callback"},
		{"POST", "/auth/logout"},
	} {
		if c := do(s, tc.method, tc.path, nil).Code; c != 404 {
			t.Errorf("%s %s must not exist without sign-in configured: %d", tc.method, tc.path, c)
		}
	}
	if body := do(s, "GET", "/", nil).Body.String(); strings.Contains(body, "Sign in") {
		t.Error("no Sign in button when sign-in is off")
	}
}

func TestAuthLoginRedirect(t *testing.T) {
	f := newFakeSSO(t)
	s := newSSOSite(t, f)
	u, c := startLogin(t, s, f, "/auth/login?next=/courses/4")
	q := u.Query()
	if u.Host != "openpak.org" || u.Path != "/account/sso/authorize" || q.Get("client") != "openkart" ||
		q.Get("redirect_uri") != "https://mktv.test/auth/callback" || q.Get("code_challenge_method") != "S256" ||
		len(q.Get("state")) < 8 || q.Get("code_challenge") == "" {
		t.Errorf("authorize URL: %s", u)
	}
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge <= 0 || c.Path != "/auth" {
		t.Errorf("flow cookie: %+v", c)
	}
	if strings.Contains(c.Value, "s3cret") {
		t.Error("the secret must never reach a cookie")
	}
}

func TestCallbackHappyPath(t *testing.T) {
	f := newFakeSSO(t)
	s := newSSOSite(t, f)
	u, flowC := startLogin(t, s, f, "/auth/login?next=/courses/4")
	w := do(s, "GET", "/auth/callback?code=good&state="+url.QueryEscape(u.Query().Get("state")), nil, flowC)
	if w.Code != 303 || w.Header().Get("Location") != "/courses/4" {
		t.Fatalf("callback: %d %s", w.Code, w.Header().Get("Location"))
	}
	if f.calls != 1 || f.form.Get("redirect_uri") != "https://mktv.test/auth/callback" {
		t.Errorf("exchange: %d %v", f.calls, f.form)
	}
	var sess *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			sess = c
		}
	}
	if sess == nil || !sess.HttpOnly || !sess.Secure || sess.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie: %+v", sess)
	}
	if strings.Contains(sess.Value, "s3cret") {
		t.Error("no secret in the session")
	}
	// The header now shows the account chip and a POST Sign out form.
	page := do(s, "GET", "/about", nil, sess).Body.String()
	if !strings.Contains(page, `<form class="inline" method="post" action="/auth/logout"><button type="submit" class="btn ghost">Sign out</button></form>`) ||
		strings.Contains(page, `href="/auth/logout"`) || !strings.Contains(page, `class="avatar-btn"`) || !strings.Contains(page, `title="Mario"`) {
		t.Errorf("signed-in header: %s", page)
	}
	me := do(s, "GET", "/me", nil, sess)
	if me.Code != 200 || !strings.Contains(me.Body.String(), "1:20.000") || !strings.Contains(me.Body.String(), "Mario") {
		t.Fatalf("me: %d %s", me.Code, me.Body)
	}
	if body := do(s, "GET", "/courses/4", nil, sess).Body.String(); !strings.Contains(body, "You (Mario)") || !strings.Contains(body, "rank 1 of 2") {
		t.Error("signed in, the course page should mark the player")
	}
	// A forged session is a stranger.
	forged := &http.Cookie{Name: cookieName, Value: strings.Replace(sess.Value, ".", "x.", 1)}
	if c := do(s, "GET", "/me", nil, forged).Code; c != 303 {
		t.Errorf("forged session: %d", c)
	}
	if c := do(s, "GET", "/me", nil).Code; c != 303 {
		t.Errorf("anonymous /me: %d", c)
	}
	// GET /auth/logout must not sign the user out (matches GET / 404 catch-all).
	if w := do(s, "GET", "/auth/logout", nil, sess); w.Code != http.StatusNotFound || len(w.Result().Cookies()) != 0 {
		t.Errorf("GET logout: %d cookies=%v, want 404 and no cookies", w.Code, w.Result().Cookies())
	}
	// POST /auth/logout clears only this site's session and returns home; openpak.org is never visited.
	out := do(s, "POST", "/auth/logout", nil, sess)
	loc := out.Header().Get("Location")
	if out.Code != 303 || loc != "/" {
		t.Errorf("logout: %d %s", out.Code, loc)
	}
	if cs := out.Result().Cookies(); len(cs) == 0 || cs[0].MaxAge >= 0 {
		t.Error("sign out should clear the session")
	}
}

func TestCallbackStateMismatch(t *testing.T) {
	f := newFakeSSO(t)
	s := newSSOSite(t, f)
	_, flowC := startLogin(t, s, f, "/auth/login")
	for name, req := range map[string]string{
		"wrong state":   "/auth/callback?code=good&state=nope",
		"missing state": "/auth/callback?code=good",
		"missing code":  "/auth/callback?state=x",
	} {
		w := do(s, "GET", req, nil, flowC)
		if w.Code != 400 || f.calls != 0 {
			t.Errorf("%s: %d, exchanges %d", name, w.Code, f.calls)
		}
		for _, c := range w.Result().Cookies() {
			if c.Name == cookieName {
				t.Errorf("%s: a session was started", name)
			}
		}
	}
	// No flow cookie at all (a callback someone made up) and a tampered one.
	if w := do(s, "GET", "/auth/callback?code=good&state=abc", nil); w.Code != 400 {
		t.Errorf("no flow cookie: %d", w.Code)
	}
	bad := &http.Cookie{Name: flowCookie, Value: "x" + flowC.Value}
	if w := do(s, "GET", "/auth/callback?code=good&state=abc", nil, bad); w.Code != 400 || f.calls != 0 {
		t.Errorf("tampered flow cookie: %d", w.Code)
	}
}

func TestCallbackExchangeFails(t *testing.T) {
	f := newFakeSSO(t)
	s := newSSOSite(t, f)
	u, flowC := startLogin(t, s, f, "/auth/login")
	state := url.QueryEscape(u.Query().Get("state"))
	w := do(s, "GET", "/auth/callback?code=bad&state="+state, nil, flowC)
	if w.Code != 502 || !strings.Contains(w.Body.String(), "Signing in did not finish") {
		t.Errorf("refused code: %d", w.Code)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			t.Error("a failed exchange must not start a session")
		}
	}
	s.cfg.CoreURL = "http://127.0.0.1:1"
	if w := do(s, "GET", "/auth/callback?code=good&state="+state, nil, flowC); w.Code != 502 {
		t.Errorf("unreachable website: %d", w.Code)
	}
}

func TestNoWiiULinked(t *testing.T) {
	f := newFakeSSO(t)
	f.pid = "null"
	s := newSSOSite(t, f)
	u, flowC := startLogin(t, s, f, "/auth/login")
	w := do(s, "GET", "/auth/callback?code=good&state="+url.QueryEscape(u.Query().Get("state")), nil, flowC)
	if w.Code != 303 {
		t.Fatalf("callback: %d", w.Code)
	}
	var sess *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			sess = c
		}
	}
	body := do(s, "GET", "/me", nil, sess).Body.String()
	if !strings.Contains(body, "no Wii U linked") || !strings.Contains(body, `href="https://openpak.org/account"`) || strings.Contains(body, "Your times") {
		t.Errorf("me without a Wii U: %s", body)
	}
}

func TestSignedOutHeader(t *testing.T) {
	f := newFakeSSO(t)
	body := do(newSSOSite(t, f), "GET", "/courses", nil).Body.String()
	if !strings.Contains(body, `class="btn ghost" href="/auth/login?next=%2fcourses"`) || strings.Contains(body, "<form") || strings.Contains(body, "assword") {
		t.Errorf("signed-out header: %s", body)
	}
}

func TestLocalPath(t *testing.T) {
	for in, want := range map[string]string{"/courses/4": "/courses/4", "//evil.test": "/", "https://evil.test": "/", "": "/", "/\\evil": "/", "/auth/logout": "/"} {
		if got := localPath(in); got != want {
			t.Errorf("localPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConfig(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if _, err := ConfigFromEnv(env(nil)); err == nil {
		t.Error("at least one game is required")
	}
	if _, err := ConfigFromEnv(env(map[string]string{"MKTV_API_URL": "http://x:1", "MKTV_CORE_URL": "http://c", "SSO_CLIENT_OPENKART_SECRET": "x", "MKTV_SESSION_KEY": "short"})); err == nil {
		t.Error("a short session key must be refused when sign-in is on")
	}
	if _, err := ConfigFromEnv(env(map[string]string{"MKTV_API_URL": "ftp://x"})); err == nil {
		t.Error("non-http URL")
	}
	c, err := ConfigFromEnv(env(map[string]string{"MKTV_API_URL": "http://x:1/"}))
	if err != nil || c.APIURL != "http://x:1" || c.Addr != ":20190" {
		t.Errorf("%+v %v", c, err)
	}
}

func TestParseCourses(t *testing.T) {
	m := parseCourses("# names\n4 Mario Kart Stadium\n  12   Toad Harbor  \nbad line\n")
	if m[4] != "Mario Kart Stadium" || m[12] != "Toad Harbor" || len(m) != 2 {
		t.Errorf("%v", m)
	}
}

// The body font is var(--font-sans); if the synced stylesheet loses it the text falls back to serif.
func TestStylesheetDefinesFontSans(t *testing.T) {
	b, err := staticFS.ReadFile("static/base.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "--font-sans:") {
		t.Error("base.css must define --font-sans (scripts/sync-css.sh)")
	}
}

func TestWeekendCupsHubAndTournamentDetails(t *testing.T) {
	// Default fake API has no official cups -> clean empty state.
	sEmpty := newSite(t, "")
	if w := do(sEmpty, "GET", "/cups", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "No Weekend Cups have been scheduled yet") {
		t.Fatalf("/cups empty: %d %s", w.Code, w.Body.String())
	}

	srv8 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/tournaments":
			_, _ = w.Write([]byte(`{"total":6,"offset":0,"limit":50,"items":[
				{"id":20001,"owner":"1","name":"Weekend Cup Live","community_code":"123456789012","official":true,"repeat_type":1,"gameset_num":12,"red_team":"Fire","blue_team":"Ice","team_scores":[420,380,0,0],"start":"2020-01-01T00:00:00Z","end":"2099-01-01T00:00:00Z","participants":14,"season":3,"created":"2026-12-01T00:00:00Z"},
				{"id":20002,"owner":"99","name":"Player Only","official":false,"participants":2,"season":1,"created":"2026-12-01T00:00:00Z"},
				{"id":20003,"owner":"1","name":"Upcoming Later","community_code":"ABC-123","official":true,"start":"2099-02-01T00:00:00Z","end":"2099-02-02T00:00:00Z","participants":1,"season":1,"created":"2026-12-01T00:00:00Z"},
				{"id":20004,"owner":"1","name":"Upcoming Soon","official":true,"start":"2099-01-10T00:00:00Z","end":"2099-01-11T00:00:00Z","participants":2,"season":1,"created":"2026-12-01T00:00:00Z"},
				{"id":20005,"owner":"1","name":"Ended Older","official":true,"start":"2021-01-01T00:00:00Z","end":"2021-01-02T00:00:00Z","participants":3,"season":1,"created":"2021-01-01T00:00:00Z"},
				{"id":20006,"owner":"1","name":"Ended Newer","official":true,"start":"2022-01-01T00:00:00Z","end":"2022-01-02T00:00:00Z","participants":4,"season":1,"created":"2022-01-01T00:00:00Z"}
			]}`))
		case "/api/v1/tournaments/20001":
			_, _ = w.Write([]byte(`{"id":20001,"owner":"1","name":"Weekend Cup Live","description":"All items weekend race.","community_code":"123456789012","official":true,"repeat_type":1,"gameset_num":12,"battle_time":180,"red_team":"Fire","blue_team":"Ice","team_scores":[420,380,0,0],"start":"2020-01-01T00:00:00Z","end":"2099-01-01T00:00:00Z","participants":14,"season":3,"created":"2026-12-01T00:00:00Z","scores":[{"rank":1,"player":"1800000006","score":55,"team":0,"updated":"2026-12-14T12:00:00Z"},{"rank":2,"player":"1800000007","score":45,"team":1,"updated":"2026-12-14T12:00:00Z"}]}`))
		case "/api/v1/tournaments/20007":
			_, _ = w.Write([]byte(`{"id":20007,"owner":"1","name":"Fixed Period Cup","official":true,"repeat_type":3,"gameset_num":5,"participants":8,"season":1,"created":"2026-12-01T00:00:00Z"}`))
		case "/api/v1/tournaments/20008":
			_, _ = w.Write([]byte(`{"id":20008,"owner":"1","name":"Daily Cup","official":true,"repeat_type":2,"gameset_num":3,"participants":4,"season":1,"created":"2026-12-01T00:00:00Z"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv8.Close()

	// Also verify unreachable MK8D does not break /cups when MK8 responds.
	s, err := New(Config{
		Addr: ":0", OpenPakURL: "https://openpak.org",
		APIURL: srv8.URL, MK8DURL: "http://127.0.0.1:1",
	})
	if err != nil {
		t.Fatal(err)
	}
	w := do(s, "GET", "/cups", nil)
	body := w.Body.String()
	wantLede := "Scheduled official cups across Mario Kart 8 and Mario Kart 8 Deluxe."
	if w.Code != 200 || !strings.Contains(body, "Weekend Cup Live") || strings.Contains(body, "Player Only") ||
		!strings.Contains(body, wantLede) || strings.Contains(body, "Mario Kart 7") ||
		!strings.Contains(body, "Mario Kart 8") || !strings.Contains(body, "Live") ||
		!strings.Contains(body, "Mario Kart 8 Deluxe") || !strings.Contains(body, "Fire 420 vs Ice 380") ||
		!strings.Contains(body, "<code>1234-5678-9012</code>") || strings.Contains(body, "<code>123456789012</code>") ||
		!strings.Contains(body, "<code>ABC-123</code>") {
		t.Fatalf("/cups body mismatch (%d): %s", w.Code, body)
	}
	order := []string{"Weekend Cup Live", "Upcoming Soon", "Upcoming Later", "Ended Newer", "Ended Older"}
	prev := -1
	for _, name := range order {
		idx := strings.Index(body, name)
		if idx <= prev {
			t.Fatalf("/cups order mismatch around %q (idx %d, prev %d): %s", name, idx, prev, body)
		}
		prev = idx
	}

	lw := do(s, "GET", "/tournaments", nil)
	if lb := lw.Body.String(); lw.Code != 200 || !strings.Contains(lb, "<code>1234-5678-9012</code>") ||
		strings.Contains(lb, "<code>123456789012</code>") || !strings.Contains(lb, "<code>ABC-123</code>") {
		t.Fatalf("/tournaments body mismatch (%d): %s", lw.Code, lb)
	}

	tw := do(s, "GET", "/tournaments/20001?season=2", nil)
	tb := tw.Body.String()
	if tw.Code != 200 || !strings.Contains(tb, "Official Cup") || !strings.Contains(tb, "Weekly") ||
		!strings.Contains(tb, "<code>1234-5678-9012</code>") || strings.Contains(tb, "<code>123456789012</code>") ||
		!strings.Contains(tb, "12 races") || !strings.Contains(tb, "Fire (420) vs Ice (380)") ||
		!strings.Contains(tb, `<td>Fire</td>`) || !strings.Contains(tb, `<td>Ice</td>`) || !strings.Contains(tb, `href="/tournaments/20001"`) ||
		strings.Contains(tb, "<form") {
		t.Fatalf("/tournaments/20001 body mismatch (%d): %s", tw.Code, tb)
	}

	fw := do(s, "GET", "/tournaments/20007", nil)
	if fb := fw.Body.String(); fw.Code != 200 || !strings.Contains(fb, "One-off · 12 races") ||
		strings.Contains(fb, "Daily") || strings.Contains(fb, "5 races") {
		t.Fatalf("/tournaments/20007 body mismatch (%d): %s", fw.Code, fb)
	}

	dw := do(s, "GET", "/tournaments/20008", nil)
	if db := dw.Body.String(); dw.Code != 200 || !strings.Contains(db, "<dd>Daily</dd>") ||
		strings.Contains(db, "races") {
		t.Fatalf("/tournaments/20008 body mismatch (%d): %s", dw.Code, db)
	}
}

func TestTournamentFormattedCode(t *testing.T) {
	for in, want := range map[string]string{
		"":               "",
		"12345678901":    "12345678901",
		"123456789012":   "1234-5678-9012",
		"000012349999":   "0000-1234-9999",
		"1234567890123":  "1234567890123",
		"12345678901a":   "12345678901a",
		"1234-5678-9012": "1234-5678-9012",
		"１２３４":           "１２３４",
	} {
		if got := (Tournament{Code: in}).FormattedCode(); got != want {
			t.Errorf("FormattedCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTournamentRepeatLabel(t *testing.T) {
	ts := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		in   Tournament
		want string
	}{
		{"zero plain", Tournament{RepeatType: 0}, ""},
		{"zero official", Tournament{RepeatType: 0, Official: true}, "One-off"},
		{"zero start", Tournament{RepeatType: 0, Start: &ts}, "One-off"},
		{"zero end", Tournament{RepeatType: 0, End: &ts}, "One-off"},
		{"weekly", Tournament{RepeatType: 1}, "Weekly"},
		{"daily", Tournament{RepeatType: 2}, "Daily"},
		{"fixed period", Tournament{RepeatType: 3}, "One-off"},
		{"unknown", Tournament{RepeatType: 4}, "Recurring (4)"},
	}
	for _, tc := range cases {
		if got := tc.in.RepeatLabel(); got != tc.want {
			t.Errorf("%s: RepeatLabel() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestTournamentGamesetLabel(t *testing.T) {
	for in, want := range map[int]string{
		-1: "",
		0:  "",
		1:  "",
		3:  "",
		4:  "",
		5:  "12 races",
		6:  "",
		12: "12 races",
	} {
		if got := (Tournament{GamesetNum: in}).GamesetLabel(); got != want {
			t.Errorf("GamesetLabel(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestTournamentScheduleAndCupsSkipMK7(t *testing.T) {
	mk7Hit := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mk8d/api/v1/tournaments/900001":
			fmt.Fprint(w, `{"id":900001,"name":"Winter Kickoff Cup","official":true,"repeat_type":3,"gameset_num":5,"battle_time":4,"season":1}`)
		case "/mk8d/api/v1/tournaments":
			fmt.Fprint(w, `{"items":[{"id":900001,"name":"Winter Kickoff Cup","official":true,"repeat_type":3,"gameset_num":5,"battle_time":4,"season":1}]}`)
		case "/mk7/api/v1/tournaments":
			mk7Hit = true
			http.Error(w, "down", http.StatusBadGateway)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	s, err := New(Config{
		MK8DURL:    server.URL + "/mk8d",
		MK7URL:     server.URL + "/mk7",
		OpenPakURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	w := do(s, "GET", "/mk8d/tournaments/900001", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("tournament status = %d", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, "4s") {
		t.Errorf("unexpected raw battle_time suffix in %s", body)
	}
	if !strings.Contains(body, "One-off · 12 races") {
		t.Errorf("expected schedule label in %s", body)
	}

	w = do(s, "GET", "/cups", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("cups status = %d", w.Code)
	}
	if mk7Hit {
		t.Errorf("/cups unexpectedly queried MK7")
	}
	if strings.Contains(w.Body.String(), "Currently unreachable") {
		t.Errorf("/cups unexpectedly flagged unreachable game")
	}
}

func TestGhostsUnsupportedReturns200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/courses":
			fmt.Fprint(w, `{"items":[{"course":4,"ranked":0,"ghosts":2}]}`)
		case "/api/v1/courses/4/ghosts":
			w.WriteHeader(http.StatusNotImplemented)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s, err := New(Config{APIURL: srv.URL, OpenPakURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	w := do(s, "GET", "/ghosts", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "This feature is unavailable on this server.") {
		t.Fatalf("/ghosts: %d %s", w.Code, w.Body.String())
	}
}

func TestAttachmentFilenameAndCacheControl(t *testing.T) {
	for in, want := range map[string]string{
		`attachment; filename="luigi_circuit.rkg"`:                "luigi_circuit.rkg",
		`attachment; filename="../../etc/passwd.rkg"`:             "passwd.rkg",
		`attachment; filename="..\\..\\evil.rkg"`:                 "evil.rkg",
		`attachment; filename=".hidden"`:                          "ghost-9.bin",
		`attachment; filename="bad name.rkg"`:                     "ghost-9.bin",
		`attachment; filename="a;b.rkg"`:                          "ghost-9.bin",
		`not a valid header`:                                      "ghost-9.bin",
		"":                                                        "ghost-9.bin",
		`attachment; filename="` + strings.Repeat("a", 130) + `"`: "ghost-9.bin",
	} {
		if got := attachmentFilename(in, 9); got != want {
			t.Errorf("attachmentFilename(%q) = %q, want %q", in, got, want)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="ghost_7.rkg"`)
		_, _ = w.Write([]byte("RKGD"))
	}))
	defer srv.Close()
	s, err := New(Config{MKWURL: srv.URL, OpenPakURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	w := do(s, "GET", "/mkw/media/7", nil)
	if w.Code != 200 || w.Header().Get("Content-Disposition") != `attachment; filename="ghost_7.rkg"` ||
		w.Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Fatalf("headers: %d %v", w.Code, w.Header())
	}
}

func TestDisplayNamesSeasonsAndEmptyTournamentTitle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mk8/api/v1/mktv":
			fmt.Fprint(w, `{"total":1,"items":[{"id":7,"owner":"10","owner_name":"Alice","name":"Drift","size":10,"created":"2026-10-30T12:00:00Z"}]}`)
		case "/mk8/api/v1/objects/7":
			fmt.Fprint(w, `{"id":7,"owner":"10","owner_name":"Alice","name":"Drift","size":10,"created":"2026-10-30T12:00:00Z"}`)
		case "/mk8/api/v1/courses", "/mk7/api/v1/courses":
			fmt.Fprint(w, `[]`)
		case "/mk8/api/v1/tournaments":
			fmt.Fprint(w, `{"total":3,"items":[
				{"id":1,"name":"Ended Cup","official":true,"community_code":"111122223333","start":"2021-01-01T00:00:00Z","end":"2021-01-02T00:00:00Z","participants":1,"season":1},
				{"id":2,"name":"Community","official":false,"participants":2,"season":1},
				{"id":3,"name":"Live Cup","official":true,"start":"2020-01-01T00:00:00Z","end":"2099-01-01T00:00:00Z","participants":3,"season":1}
			]}`)
		case "/mk8/api/v1/tournaments/42":
			fmt.Fprint(w, `{"id":42,"owner":"10","owner_name":"HostBob","name":"","participants":2,"season":2,"current_season":4,"scores":[{"rank":1,"player":"20","name":"RacerEve","score":99,"updated":"2026-12-01T00:00:00Z"}]}`)
		case "/mk7/api/v1/tournaments/99":
			fmt.Fprint(w, `{"id":99,"owner":"10","name":"","participants":1}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s, err := New(Config{APIURL: srv.URL + "/mk8", MK7URL: srv.URL + "/mk7", PublicURL: "https://kart.openpak.org", OpenPakURL: "https://openpak.org"})
	if err != nil {
		t.Fatal(err)
	}

	hb := do(s, "GET", "/highlights", nil).Body.String()
	if !strings.Contains(hb, "Alice") || strings.Contains(hb, "Player 10") {
		t.Errorf("highlight tile owner_name: %s", hb)
	}
	hdb := do(s, "GET", "/highlights/7", nil).Body.String()
	if !strings.Contains(hdb, "Alice") {
		t.Errorf("highlight detail owner_name: %s", hdb)
	}

	tb := do(s, "GET", "/tournaments/42?season=2", nil).Body.String()
	for _, want := range []string{"<h1>Tournament 42</h1>", "HostBob", "RacerEve", `href="/tournaments/42?season=1">previous</a>`, `href="/tournaments/42?season=3">next</a>`, `href="/tournaments/42">current</a>`} {
		if !strings.Contains(tb, want) {
			t.Errorf("tournament 42 missing %q in %s", want, tb)
		}
	}
	c7 := do(s, "GET", "/mk7/tournaments/99", nil).Body.String()
	if !strings.Contains(c7, "<h1>Community 99</h1>") {
		t.Errorf("mk7 fallback title: %s", c7)
	}

	gh := do(s, "GET", "/mk8", nil).Body.String()
	if !strings.Contains(gh, `class="badge official"`) || !strings.Contains(gh, `class="badge live"`) || !strings.Contains(gh, "<code>1111-2222-3333</code>") {
		t.Errorf("gamehome tournament badges/code: %s", gh)
	}
	if strings.Index(gh, "Live Cup") >= strings.Index(gh, "Ended Cup") || strings.Index(gh, "Ended Cup") >= strings.Index(gh, "Community") {
		t.Errorf("gamehome tournament order: %s", gh)
	}
}

func TestMeMKWPlayerColumn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/mkw/v1/users/8899001122/rankings" {
			fmt.Fprint(w, `{"players":["101","202"],"items":[{"player":"101","course":0,"rank":1,"of":5,"time":"1:20.000"},{"player":"202","course":0,"rank":3,"of":5,"time":"1:25.000"}]}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	f := newFakeSSO(t)
	f.pid = "null"
	f.extra = `,"wfc_user_id":8899001122`
	s, err := New(Config{
		MKWURL: srv.URL, PublicURL: "https://mktv.test", OpenPakURL: "https://openpak.org",
		CoreURL: f.srv.URL, SSOSecret: "s3cret", SessionKey: strings.Repeat("k", 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	sess := signIn(t, s, f)
	b := do(s, "GET", "/me", nil, sess).Body.String()
	for _, want := range []string{`<th scope="col">Player</th>`, "Player 101", "Player 202"} {
		if !strings.Contains(b, want) {
			t.Errorf("/me missing %q in %s", want, b)
		}
	}
}

func TestSEOHeadNoInlineStyleAndLoginNextQuery(t *testing.T) {
	f := newFakeSSO(t)
	s := newSSOSite(t, f)
	b := do(s, "GET", "/courses/4?page=2&ghost_page=1", nil).Body.String()
	for _, want := range []string{
		`<link rel="canonical" href="https://mktv.test/courses/4">`,
		`<meta property="og:url" content="https://mktv.test/courses/4">`,
		`<meta name="twitter:card" content="summary">`,
		`Mario Kart 8 time-trial rankings and ghosts for Course 4 on OpenPak.`,
		`class="muted foot-blurb"`,
		`href="/auth/login?next=%2fcourses%2f4%3fpage%3d2%26ghost_page%3d1"`,
	} {
		if !strings.Contains(b, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(b, "style=") {
		t.Errorf("unexpected inline style attribute in layout")
	}
	tb := do(s, "GET", "/tournaments/20000", nil).Body.String()
	if !strings.Contains(tb, "Cup (code 1111-2222-3333) in Mario Kart 8 on OpenKart.") {
		t.Errorf("tournament meta description missing in %s", tb)
	}
	p := pager(2, 60, "/courses/4")
	if p.Prev != "/courses/4?page=1" || p.Next != "/courses/4?page=3" {
		t.Fatalf("pager: %+v", p)
	}
}

func TestTournamentLeaderboardPaginationAndRuleBadges(t *testing.T) {
	badges := (Tournament{Attributes: []int64{1, 3, 1, 1, 1, 1, 1}}).RuleBadges("mk8d")
	if !slices.Equal(badges, []string{"150cc Grand Prix", "No Teams", "All Vehicles", "No Smart Steering"}) {
		t.Fatalf("mk8d solo badges = %v", badges)
	}
	teamBadges := (Tournament{Attributes: []int64{1, 9, 2, 2, 9, 2}}).RuleBadges("mk8d")
	if !slices.Equal(teamBadges, []string{"Team Game", "Smart Steering OK"}) {
		t.Fatalf("mk8d team badges = %v", teamBadges)
	}
	if got := (Tournament{Attributes: []int64{1, 3, 3, 1, 1, 1}}).RuleBadges("mk7"); got != nil {
		t.Fatalf("mk7 badges = %v, want nil", got)
	}

	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		switch r.URL.Path {
		case "/api/v1/tournaments/1":
			fmt.Fprint(w, `{"id":1,"name":"Big Cup","official":true,"season":3,"current_season":4,"total_scores":250,"attributes":[1,3,1,2,1],"start":"2026-12-01T10:30:00Z","scores":[{"rank":101,"player":"10","score":50,"updated":"2026-12-02T11:00:00Z"}]}`)
		case "/api/v1/tournaments/2":
			fmt.Fprint(w, `{"id":2,"name":"Small Cup","season":1,"total_scores":100,"scores":[{"rank":1,"player":"10","score":50,"updated":"2026-12-02T11:00:00Z"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := New(Config{MK8DURL: srv.URL, OpenPakURL: "https://openpak.org"})
	if err != nil {
		t.Fatal(err)
	}
	w := do(s, "GET", "/mk8d/tournaments/1?season=3&page=2", nil)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if gotQuery != "limit=100&offset=100&season=3" {
		t.Errorf("upstream query = %q, want limit=100&offset=100&season=3", gotQuery)
	}
	b := w.Body.String()
	for _, want := range []string{
		"150cc Grand Prix",
		"Team Game",
		"All Vehicles",
		`href="/mk8d/tournaments/1?season=3&amp;page=1"`,
		`href="/mk8d/tournaments/1?season=3&amp;page=3"`,
		"Page 2 of 3",
		`<time datetime="2026-12-01T10:30:00Z" data-abs>2026-12-01 10:30 UTC</time>`,
		`<time datetime="2026-12-02T11:00:00Z"`,
	} {
		if !strings.Contains(b, want) {
			t.Errorf("missing %q in %s", want, b)
		}
	}

	sw := do(s, "GET", "/mk8d/tournaments/2", nil)
	if sw.Code != 200 || strings.Contains(sw.Body.String(), `class="pager"`) {
		t.Errorf("total_scores=100 must not render pager: %d", sw.Code)
	}
}

func TestCourseRankingGhostLink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/courses":
			fmt.Fprint(w, `{"items":[{"course":0,"ranked":2,"ghosts":0},{"course":1,"ranked":1,"ghosts":0}]}`)
		case "/api/v1/courses/0/rankings":
			fmt.Fprint(w, `{"total":2,"offset":0,"limit":20,"items":[{"rank":1,"player":"10","time":"1:20.000","updated":"2026-10-30T12:00:00Z","ghost":42},{"rank":2,"player":"11","time":"1:25.000","updated":"2026-10-30T12:00:00Z"}]}`)
		case "/api/v1/courses/1/rankings":
			fmt.Fprint(w, `{"total":1,"offset":0,"limit":20,"items":[{"rank":1,"player":"10","time":"1:20.000","updated":"2026-10-30T12:00:00Z"}]}`)
		case "/api/v1/courses/0/ghosts", "/api/v1/courses/1/ghosts":
			fmt.Fprint(w, `{"total":0,"offset":0,"limit":10,"items":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := New(Config{MK8DURL: srv.URL, OpenPakURL: "https://openpak.org"})
	if err != nil {
		t.Fatal(err)
	}
	s.pub.base = "http://127.0.0.1:1"

	with := do(s, "GET", "/mk8d/courses/0", nil).Body.String()
	if !strings.Contains(with, `<th scope="col">Ghost</th>`) || !strings.Contains(with, `<a href="/mk8d/media/42">Ghost</a>`) {
		t.Errorf("expected inline ghost link: %s", with)
	}
	without := do(s, "GET", "/mk8d/courses/1", nil).Body.String()
	if strings.Contains(without, `<th scope="col">Ghost</th>`) {
		t.Errorf("unexpected Ghost column when no row has a ghost: %s", without)
	}
}

func TestMKWComboAndRegionFilter(t *testing.T) {
	var pubHits atomic.Int32
	pub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pubHits.Add(1)
		fmt.Fprint(w, `{"total":1,"offset":0,"limit":20,"rows":[{"rank":1,"account_id":"w1","name":"WorldOne","score":70000,"display":"1:10.000","updated_at":"2026-10-30T12:00:00Z"}]}`)
	}))
	defer pub.Close()

	var lastRegion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/mkw/v1/courses":
			fmt.Fprint(w, `{"items":[{"course":8,"ranked":25,"ghosts":1}]}`)
		case "/api/mkw/v1/courses/8/rankings":
			lastRegion = r.URL.Query().Get("region")
			fmt.Fprint(w, `{"total":25,"offset":0,"limit":20,"items":[{"rank":1,"player":"77","name":"Kenta","time":"1:12.345","updated":"2026-10-30T12:00:00Z","ghost":99}]}`)
		case "/api/mkw/v1/courses/8/ghosts":
			fmt.Fprint(w, `{"total":15,"offset":0,"limit":10,"items":[{"id":99,"owner":"77","name":"Kenta","size":1024,"time":"1:12.345","character_name":"Funky Kong","vehicle_name":"Flame Runner","controller_name":"Wii Wheel","drift_type":"automatic","laps_ms":[24000,24100,24245],"updated":"2026-10-30T12:00:00Z"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := New(Config{MKWURL: srv.URL, OpenPakURL: pub.URL})
	if err != nil {
		t.Fatal(err)
	}

	// Regional query bypasses publicRanks and queries game API directly.
	w := do(s, "GET", "/mkw/courses/8?region=1", nil)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if pubHits.Load() != 0 || lastRegion != "1" {
		t.Errorf("pubHits=%d lastRegion=%q, want 0 and 1", pubHits.Load(), lastRegion)
	}
	b := w.Body.String()
	for _, want := range []string{
		"aria-label=\"Region\"",
		`href="/mkw/courses/8?region=1" aria-current="page">Japan</a>`,
		"Kenta",
		`<a href="/mkw/media/99">Ghost</a>`,
		"Funky Kong · Flame Runner · Automatic · Wii Wheel",
		"0:24.000 / 0:24.100 / 0:24.245",
		`href="/mkw/courses/8?region=1&amp;page=2"`,
		`href="/mkw/courses/8?page=1&amp;region=1&amp;ghost_page=2#ghosts"`,
	} {
		if !strings.Contains(b, want) {
			t.Errorf("course missing %q in %s", want, b)
		}
	}

	// MKW ghosts page also displays the combo summary.
	gb := do(s, "GET", "/mkw/ghosts", nil).Body.String()
	if !strings.Contains(gb, "Funky Kong · Flame Runner · Automatic · Wii Wheel") || !strings.Contains(gb, "0:24.000 / 0:24.100 / 0:24.245") {
		t.Errorf("ghosts page missing combo or laps: %s", gb)
	}

	// Worldwide query (region=0 or omitted) uses publicRanks.
	wb := do(s, "GET", "/mkw/courses/8?region=0", nil).Body.String()
	if pubHits.Load() != 1 || !strings.Contains(wb, "WorldOne") {
		t.Errorf("expected publicRanks on region=0 (pubHits=%d): %s", pubHits.Load(), wb)
	}
}

func TestCCAndOfficialFilters(t *testing.T) {
	var seenOfficial string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/courses":
			// 0 = Mario Circuit 150cc, 64 = Mario Circuit 200cc
			fmt.Fprint(w, `{"items":[{"course":0,"ranked":3,"ghosts":1},{"course":64,"ranked":2,"ghosts":1}]}`)
		case "/api/v1/courses/0/ghosts":
			fmt.Fprint(w, `{"total":1,"items":[{"id":10,"owner":"1","name":"Slow","size":100,"time":"1:50.000","updated":"2026-10-30T12:00:00Z"}]}`)
		case "/api/v1/courses/64/ghosts":
			fmt.Fprint(w, `{"total":1,"items":[{"id":20,"owner":"2","name":"Fast","size":100,"time":"1:10.000","updated":"2026-10-30T12:00:00Z"}]}`)
		case "/api/v1/tournaments":
			seenOfficial = r.URL.Query().Get("official")
			fmt.Fprint(w, `{"total":25,"offset":0,"limit":20,"items":[{"id":1,"name":"OffCup","official":true,"participants":5,"season":1}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := New(Config{MK8DURL: srv.URL, MK7URL: srv.URL, OpenPakURL: "https://openpak.org"})
	if err != nil {
		t.Fatal(err)
	}

	// MK8D game home ?cc=200 filters course chips to 200cc while keeping total ghost stat = 2.
	gh := do(s, "GET", "/mk8d?cc=200", nil).Body.String()
	if !strings.Contains(gh, "Mario Circuit · 200cc") || strings.Contains(gh, "Mario Circuit · 150cc") ||
		!strings.Contains(gh, "<b>2</b><span>ghosts</span>") {
		t.Errorf("mk8d ?cc=200 mismatch: %s", gh)
	}
	// MK8D ghosts ?cc=150 shows only 150cc group.
	g150 := do(s, "GET", "/mk8d/ghosts?cc=150", nil).Body.String()
	if !strings.Contains(g150, "Slow") || strings.Contains(g150, "Fast") {
		t.Errorf("mk8d/ghosts ?cc=150 mismatch: %s", g150)
	}

	// MK8D tournaments ?official=true forwards parameter and preserves it in pager.
	tw := do(s, "GET", "/mk8d/tournaments?official=true", nil).Body.String()
	if seenOfficial != "true" || !strings.Contains(tw, `href="/mk8d/tournaments?official=true&amp;page=2"`) ||
		!strings.Contains(tw, `href="/mk8d/tournaments?official=true" aria-current="page">Official only</a>`) {
		t.Errorf("official filter mismatch (seen=%q): %s", seenOfficial, tw)
	}
	// MK7 does not render official filter bar.
	t7 := do(s, "GET", "/mk7/tournaments", nil).Body.String()
	if strings.Contains(t7, "Official only") {
		t.Errorf("mk7 should not render official filter: %s", t7)
	}
}

func TestAPIClientCacheEvictionAndCoalescing(t *testing.T) {
	var hits atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 && r.URL.Path == "/slow" {
			close(started)
			<-release
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := newAPIClient(srv.URL, "", "")
	c.ttl = time.Minute

	// Seed 513 expired entries plus 1 fresh entry; storing a new entry evicts only expired ones.
	old := time.Now().Add(-2 * time.Minute)
	for i := 0; i < 513; i++ {
		c.cache[fmt.Sprintf("/old-%d", i)] = cached{at: old, body: []byte("x")}
	}
	c.cache["/fresh"] = cached{at: time.Now(), body: []byte("keep")}
	if _, err := c.raw(context.Background(), "/new"); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	_, hasFresh := c.cache["/fresh"]
	_, hasOld := c.cache["/old-0"]
	c.mu.Unlock()
	if !hasFresh || hasOld {
		t.Fatalf("eviction failed: hasFresh=%v hasOld=%v", hasFresh, hasOld)
	}

	// Concurrent misses coalesce into one upstream request; canceled waiter returns promptly.
	hits.Store(0)
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, err := c.raw(context.Background(), "/slow")
			if err != nil || string(b) != `{"ok":true}` {
				t.Errorf("waiter got %q %v", b, err)
			}
		}()
	}
	<-started
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.raw(cancelCtx, "/slow"); err == nil {
		t.Error("expected context cancellation error")
	}
	// Also test cancellation while already blocked on inflight call.
	wctx, wcancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer wcancel()
	if _, err := c.raw(wctx, "/slow"); err == nil {
		t.Error("expected timeout error for blocked waiter")
	}
	close(release)
	wg.Wait()
	if got := hits.Load(); got != 1 {
		t.Errorf("upstream hits = %d, want 1", got)
	}
}

func TestMK8RuleBadgesAndLabels(t *testing.T) {
	cases := []struct {
		name  string
		slug  string
		attrs []int64
		want  []string
	}{
		{
			name:  "mk8 default solo 20 attrs",
			slug:  "mk8",
			attrs: []int64{1, 3, 3, 1, 1, 1, 1, 1, 1, 3, 1, 3, 1, 1, 0, 0, 0, 0, 0, 0},
			want:  []string{"150cc Grand Prix", "No Teams", "All Vehicles"},
		},
		{
			name:  "mk8 team cup",
			slug:  "mk8",
			attrs: []int64{1, 3, 3, 1, 2, 1, 1, 1, 1, 3, 1, 3, 1, 1, 0, 0, 0, 0, 0, 0},
			want:  []string{"150cc Grand Prix", "Team Game", "All Vehicles"},
		},
		{
			name:  "mk8 ignores mk8d team index a[3] and unknown mode/vehicle",
			slug:  "mk8",
			attrs: []int64{1, 5, 3, 2, 1, 2},
			want:  []string{"No Teams"},
		},
		{
			name:  "mk8 short slice omits missing indices",
			slug:  "mk8",
			attrs: []int64{1, 3, 3, 1, 1},
			want:  []string{"150cc Grand Prix", "No Teams"},
		},
		{
			name:  "mk8 unknown or empty attributes return nil",
			slug:  "mk8",
			attrs: []int64{1, 0, 0, 1, 0, 0},
			want:  nil,
		},
		{
			name:  "mk8 nil attributes",
			slug:  "mk8",
			attrs: nil,
			want:  nil,
		},
		{
			name:  "mk8d default with smart steering",
			slug:  "mk8d",
			attrs: []int64{1, 3, 1, 1, 1, 1, 1, 1, 3, 1, 1},
			want:  []string{"150cc Grand Prix", "No Teams", "All Vehicles", "No Smart Steering"},
		},
		{
			name:  "mkw returns nil",
			slug:  "mkw",
			attrs: []int64{1, 3, 3, 1, 1, 1},
			want:  nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := (Tournament{Attributes: tc.attrs}).RuleBadges(tc.slug)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("RuleBadges(%q, %v) = %v, want %v", tc.slug, tc.attrs, got, tc.want)
			}
		})
	}

	cup := Tournament{RepeatType: 3, GamesetNum: 5}
	if got := cup.RepeatLabel(); got != "One-off" {
		t.Errorf("RepeatLabel(3) = %q, want One-off", got)
	}
	if got := cup.GamesetLabel(); got != "12 races" {
		t.Errorf("GamesetLabel(5) = %q, want 12 races", got)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/tournaments/900001":
			fmt.Fprint(w, `{"id":900001,"owner":"1","name":"Winter Kickoff Cup","official":true,"season":1,"repeat_type":3,"gameset_num":5,"attributes":[1,3,3,1,1,1,1,1,1,3,1,3,1,1,0,0,0,0,0,0],"scores":[]}`)
		case "/api/v1/tournaments/900002":
			fmt.Fprint(w, `{"id":900002,"owner":"1","name":"Fire vs Snow Cup","official":true,"season":1,"repeat_type":3,"gameset_num":5,"red_team":"Fire","blue_team":"Snow","attributes":[1,3,3,1,2,1,1,1,1,3,1,3,1,1,0,0,0,0,0,0],"scores":[]}`)
		case "/api/v1/objects/10":
			fmt.Fprint(w, `{"id":10,"owner":"42","owner_name":"Peach","name":"Final Lap","size":1024,"data_type":1,"created":"2026-12-10T00:00:00Z","updated":"2026-12-10T00:00:00Z"}`)
		case "/api/v1/objects/11":
			fmt.Fprint(w, `{"id":11,"owner":"42","name":"","size":1024,"data_type":1,"created":"2026-12-10T00:00:00Z","updated":"2026-12-10T00:00:00Z"}`)
		case "/api/v1/courses":
			fmt.Fprint(w, `{"items":[{"course":16,"ranked":0,"ghosts":2}]}`)
		case "/api/v1/courses/16/rankings":
			fmt.Fprint(w, `{"total":0,"offset":0,"limit":20,"items":[]}`)
		case "/api/v1/courses/16/ghosts":
			fmt.Fprint(w, `{"total":2,"offset":0,"limit":10,"items":[{"id":20,"owner":"50","owner_name":"Toad","name":"raw-slot","size":512,"updated":"2026-12-10T00:00:00Z"},{"id":21,"owner":"51","name":"","size":512,"updated":"2026-12-10T00:00:00Z"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := New(Config{APIURL: srv.URL, OpenPakURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	b1 := do(s, "GET", "/tournaments/900001", nil).Body.String()
	for _, want := range []string{"One-off · 12 races", "150cc Grand Prix", "No Teams", "All Vehicles"} {
		if !strings.Contains(b1, want) {
			t.Errorf("/tournaments/900001 missing %q in %s", want, b1)
		}
	}
	b2 := do(s, "GET", "/tournaments/900002", nil).Body.String()
	for _, want := range []string{"150cc Grand Prix", "Team Game", "All Vehicles"} {
		if !strings.Contains(b2, want) {
			t.Errorf("/tournaments/900002 missing %q in %s", want, b2)
		}
	}

	// Highlight with and without OwnerName / Name.
	h1 := do(s, "GET", "/highlights/10", nil).Body.String()
	if !strings.Contains(h1, "<h1>Final Lap</h1>") || !strings.Contains(h1, "<dd>Peach</dd>") {
		t.Errorf("/highlights/10 unexpected rendering: %s", h1)
	}
	h2 := do(s, "GET", "/highlights/11", nil).Body.String()
	if !strings.Contains(h2, "<h1>Highlight 11</h1>") || !strings.Contains(h2, "<dd>Player 42</dd>") {
		t.Errorf("/highlights/11 unexpected rendering: %s", h2)
	}

	// Course ghost rows with OwnerName vs empty OwnerName/Name.
	c1 := do(s, "GET", "/courses/16", nil).Body.String()
	if !strings.Contains(c1, `<span class="name">Toad</span>`) || strings.Contains(c1, "raw-slot") || !strings.Contains(c1, `<span class="name">Player 51</span>`) {
		t.Errorf("/courses/16 unexpected ghost rendering: %s", c1)
	}
}

func TestUpstreamBadRequestAndMediaZero(t *testing.T) {
	var zeroCalls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/mkw/v1/objects/0/body":
			zeroCalls.Add(1)
			w.WriteHeader(http.StatusBadRequest)
		case "/api/mkw/v1/objects/400/body":
			w.WriteHeader(http.StatusBadRequest)
		case "/api/mkw/v1/objects/500/body":
			w.WriteHeader(http.StatusInternalServerError)
		case "/api/mkw/v1/tournaments/400":
			w.WriteHeader(http.StatusBadRequest)
		case "/api/mkw/v1/tournaments/502":
			w.WriteHeader(http.StatusBadGateway)
		case "/api/mkw/v1/courses/40/rankings", "/api/mkw/v1/courses/40/ghosts":
			w.WriteHeader(http.StatusBadRequest)
		case "/api/mkw/v1/courses/41/rankings":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/api/mkw/v1/courses/41/ghosts":
			fmt.Fprint(w, `{"total":0,"offset":0,"limit":10,"items":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := New(Config{MKWURL: srv.URL, OpenPakURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	// media id == 0 returns 404 without calling upstream.
	if c := do(s, "GET", "/mkw/media/0", nil).Code; c != http.StatusNotFound {
		t.Errorf("/mkw/media/0: got %d, want 404", c)
	}
	if n := zeroCalls.Load(); n != 0 {
		t.Errorf("/mkw/media/0 called upstream %d times, want 0", n)
	}

	// Upstream 400 maps to 404 (not 503); 5xx stays 503.
	cases := map[string]int{
		"/mkw/media/400":       http.StatusNotFound,
		"/mkw/media/500":       http.StatusServiceUnavailable,
		"/mkw/tournaments/400": http.StatusNotFound,
		"/mkw/tournaments/502": http.StatusServiceUnavailable,
		"/mkw/courses/40":      http.StatusOK, // getList treats errNotFound as unsupported, not 503
		"/mkw/courses/41":      http.StatusServiceUnavailable,
	}
	for path, want := range cases {
		if got := do(s, "GET", path, nil).Code; got != want {
			t.Errorf("GET %s: got %d, want %d", path, got, want)
		}
	}

	// Direct apiClient.raw check: 400 -> errNotFound, 502 -> generic error.
	api := s.games[0].api
	if _, err := api.raw(context.Background(), "/tournaments/400"); !errors.Is(err, errNotFound) {
		t.Errorf("raw 400 err = %v, want errNotFound", err)
	}
	if _, err := api.raw(context.Background(), "/tournaments/502"); err == nil || errors.Is(err, errNotFound) {
		t.Errorf("raw 502 err = %v, want non-errNotFound error", err)
	}
}

func TestMeMKWPlayerZeroOmitted(t *testing.T) {
	for _, tc := range []struct {
		name       string
		body       string
		wantHeader bool
		wantPlayer bool
	}{
		{
			name:       "all unset",
			body:       `{"players":[],"items":[{"player":"","course":0,"rank":1,"of":5,"time":"1:20.000"},{"player":"0","course":1,"rank":2,"of":5,"time":"1:25.000"}]}`,
			wantHeader: false,
			wantPlayer: false,
		},
		{
			name:       "mixed",
			body:       `{"players":["101"],"items":[{"player":"0","course":0,"rank":1,"of":5,"time":"1:20.000"},{"player":"101","course":1,"rank":2,"of":5,"time":"1:25.000"}]}`,
			wantHeader: true,
			wantPlayer: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/mkw/v1/users/8899001122/rankings" {
					fmt.Fprint(w, tc.body)
					return
				}
				http.NotFound(w, r)
			}))
			defer srv.Close()
			f := newFakeSSO(t)
			f.pid = "null"
			f.extra = `,"wfc_user_id":8899001122`
			s, err := New(Config{
				MKWURL: srv.URL, PublicURL: "https://mktv.test", OpenPakURL: srv.URL,
				CoreURL: f.srv.URL, SSOSecret: "s3cret", SessionKey: strings.Repeat("k", 32),
			})
			if err != nil {
				t.Fatal(err)
			}
			b := do(s, "GET", "/me", nil, signIn(t, s, f)).Body.String()
			if strings.Contains(b, "Player 0") {
				t.Errorf("/me rendered Player 0 in %s", b)
			}
			if got := strings.Contains(b, `<th scope="col">Player</th>`); got != tc.wantHeader {
				t.Errorf("/me Player column header = %v, want %v", got, tc.wantHeader)
			}
			if got := strings.Contains(b, "Player 101"); got != tc.wantPlayer {
				t.Errorf("/me Player 101 = %v, want %v", got, tc.wantPlayer)
			}
		})
	}
}

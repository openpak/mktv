package site

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMKWCompetitionsAndCupsSkipAndReadiness(t *testing.T) {
	var mkwCupHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/mkw/v1/tournaments" && r.URL.Query().Get("official") == "true" {
			mkwCupHits.Add(1)
		}
		switch r.URL.Path {
		case "/api/mkw/v1/courses":
			fmt.Fprint(w, `{"items":[{"course":8,"ranked":0,"ghosts":0}]}`)
		case "/api/mkw/v1/tournaments":
			fmt.Fprint(w, `{"total":2,"offset":0,"limit":20,"items":[{"id":101,"ranked":12,"best_ms":65432,"best":"1:05.432","updated":"2026-12-10T09:00:00Z"},{"id":102,"ranked":1,"best_ms":70000,"best":"1:10.000","updated":"2026-12-11T10:00:00Z"}]}`)
		case "/api/mkw/v1/tournaments/101":
			fmt.Fprint(w, `{"id":101,"ranked":12,"best_ms":65432,"best":"1:05.432","updated":"2026-12-10T09:00:00Z","rankings":[{"rank":1,"player":"77","name":"Kenta","time_ms":65432,"time":"1:05.432","updated":"2026-12-10T09:00:00Z","ghost":555},{"rank":2,"player":"78","time_ms":66000,"time":"1:06.000","updated":"2026-12-10T09:05:00Z"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := New(Config{MKWURL: srv.URL, OpenPakURL: "https://openpak.org"})
	if err != nil {
		t.Fatal(err)
	}

	home := do(s, "GET", "/mkw", nil)
	if home.Code != 200 {
		t.Fatalf("/mkw status = %d", home.Code)
	}
	hb := home.Body.String()
	for _, want := range []string{"<b>2</b><span>competitions</span>", "Competition #101", "1:05.432", "12 players", `href="/mkw/tournaments">All competitions</a>`} {
		if !strings.Contains(hb, want) {
			t.Errorf("/mkw missing %q in %s", want, hb)
		}
	}

	list := do(s, "GET", "/mkw/tournaments", nil)
	if list.Code != 200 {
		t.Fatalf("/mkw/tournaments status = %d", list.Code)
	}
	lb := list.Body.String()
	for _, want := range []string{"<h1>Competitions</h1>", "Competition #101", "Competition #102", "1:05.432", "12 players", "1 player", `<time datetime="2026-12-10T09:00:00Z"`} {
		if !strings.Contains(lb, want) {
			t.Errorf("/mkw/tournaments missing %q in %s", want, lb)
		}
	}
	if strings.Contains(lb, "Official only") {
		t.Errorf("/mkw/tournaments must not render official filter")
	}

	detail := do(s, "GET", "/mkw/tournaments/101", nil)
	if detail.Code != 200 {
		t.Fatalf("/mkw/tournaments/101 status = %d", detail.Code)
	}
	db := detail.Body.String()
	for _, want := range []string{
		"<h1>Competition #101</h1>",
		`<dt>Ranked</dt><dd>12</dd>`,
		`<dt>Best time</dt><dd>1:05.432</dd>`,
		`<time datetime="2026-12-10T09:00:00Z" data-abs>2026-12-10 09:00 UTC</time>`,
		"Kenta",
		"Player 78",
		`<a href="/mkw/media/555">Ghost</a>`,
		`href="/mkw/tournaments">All competitions</a>`,
	} {
		if !strings.Contains(db, want) {
			t.Errorf("/mkw/tournaments/101 missing %q in %s", want, db)
		}
	}

	// Out-of-range contest IDs return 404.
	for _, p := range []string{"/mkw/tournaments/0", "/mkw/tournaments/31", "/mkw/tournaments/32768", "/mkw/tournaments/abc"} {
		if w := do(s, "GET", p, nil); w.Code != 404 {
			t.Errorf("%s: got %d, want 404", p, w.Code)
		}
	}

	// /cups must skip mkw completely.
	cups := do(s, "GET", "/cups", nil)
	if cups.Code != 200 || mkwCupHits.Load() != 0 || strings.Contains(cups.Body.String(), "Competition #101") {
		t.Errorf("/cups status=%d hits=%d body=%s", cups.Code, mkwCupHits.Load(), cups.Body.String())
	}

	// /readyz unmarshals MKW's /tournaments?limit=1 cleanly.
	if rz := do(s, "GET", "/readyz", nil); rz.Code != 200 {
		t.Fatalf("/readyz status = %d (%s)", rz.Code, rz.Body.String())
	}
}

func TestTournamentMyScoreBanner(t *testing.T) {
	f := newFakeSSO(t)
	f.pid = "1800000005"
	f.extra = `,"switch_pid":"999001"`

	var gotMK8Player, gotMK8DPlayer, gotMK7Player string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mk8/api/v1/tournaments/1":
			gotMK8Player = r.URL.Query().Get("player")
			fmt.Fprint(w, `{"id":1,"name":"Solo Cup","season":1,"scores":[{"rank":1,"player":"10","score":99,"updated":"2026-12-10T10:00:00Z"}],"my_score":{"rank":142,"player":"1800000005","score":24,"updated":"2026-12-11T12:00:00Z"}}`)
		case "/mk8d/api/v1/tournaments/2":
			gotMK8DPlayer = r.URL.Query().Get("player")
			fmt.Fprint(w, `{"id":2,"name":"Team Cup","season":1,"red_team":"Fire","blue_team":"Ice","team_scores":[100,90],"scores":[{"rank":1,"player":"10","score":99,"team":0,"updated":"2026-12-10T10:00:00Z"}],"my_score":{"rank":55,"player":"999001","score":41,"team":1,"updated":"2026-12-11T12:00:00Z"}}`)
		case "/mk8/api/v1/tournaments/3":
			// Player is already listed in scores -> banner must be omitted.
			fmt.Fprint(w, `{"id":3,"name":"Top Cup","season":1,"scores":[{"rank":2,"player":"1800000005","score":88,"updated":"2026-12-10T10:00:00Z"}],"my_score":{"rank":2,"player":"1800000005","score":88,"updated":"2026-12-10T10:00:00Z"}}`)
		case "/mk7/api/v1/tournaments/4":
			gotMK7Player = r.URL.Query().Get("player")
			fmt.Fprint(w, `{"id":4,"name":"MK7 Club"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := New(Config{
		APIURL: srv.URL + "/mk8", MK8DURL: srv.URL + "/mk8d", MK7URL: srv.URL + "/mk7",
		PublicURL: "https://mktv.test", OpenPakURL: "https://openpak.org",
		CoreURL: f.srv.URL, SSOSecret: "s3cret", SessionKey: strings.Repeat("k", 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	sess := signIn(t, s, f)

	b1 := do(s, "GET", "/tournaments/1", nil, sess).Body.String()
	if gotMK8Player != "1800000005" {
		t.Errorf("mk8 player query = %q, want 1800000005", gotMK8Player)
	}
	for _, want := range []string{"Your standing:", "#142", "score <b>24</b>", `<time datetime="2026-12-11T12:00:00Z"`} {
		if !strings.Contains(b1, want) {
			t.Errorf("mk8 banner missing %q in %s", want, b1)
		}
	}

	b2 := do(s, "GET", "/mk8d/tournaments/2", nil, sess).Body.String()
	if gotMK8DPlayer != "999001" {
		t.Errorf("mk8d player query = %q, want 999001", gotMK8DPlayer)
	}
	for _, want := range []string{"Your standing:", "#55", "Ice", "score <b>41</b>"} {
		if !strings.Contains(b2, want) {
			t.Errorf("mk8d team banner missing %q in %s", want, b2)
		}
	}

	b3 := do(s, "GET", "/tournaments/3", nil, sess).Body.String()
	if strings.Contains(b3, "Your standing:") {
		t.Errorf("banner must not render when player is already in scores: %s", b3)
	}

	if w := do(s, "GET", "/mk7/tournaments/4", nil, sess); w.Code != 200 || gotMK7Player != "" {
		t.Errorf("mk7 status=%d player=%q", w.Code, gotMK7Player)
	}
}

func TestMeTournamentStandingsAndGracefulErrors(t *testing.T) {
	f := newFakeSSO(t)
	f.pid = "1800000005"
	f.extra = `,"switch_pid":"999001"`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mk8/api/v1/players/1800000005/rankings":
			fmt.Fprint(w, `{"items":[{"course":16,"rank":1,"of":5,"time":"1:40.000"}]}`)
		case "/mk8/api/v1/players/1800000005/tournaments":
			fmt.Fprint(w, `{"total":2,"items":[{"id":77,"name":"Winter Cup","official":true,"season":3,"rank":4,"score":62,"team":0,"updated":"2026-12-12T08:00:00Z"},{"id":88,"name":"","official":false,"season":1,"rank":9,"score":15,"updated":"2026-12-10T08:00:00Z"}]}`)
		case "/mk8/api/v1/mktv":
			fmt.Fprint(w, `{"total":0,"items":[]}`)
		case "/mk8d/api/v1/players/999001/rankings":
			fmt.Fprint(w, `{"items":[{"course":0,"rank":2,"of":8,"time":"1:45.000"}]}`)
		case "/mk8d/api/v1/players/999001/tournaments":
			http.NotFound(w, r) // older backend without endpoint
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := New(Config{
		APIURL: srv.URL + "/mk8", MK8DURL: srv.URL + "/mk8d",
		PublicURL: "https://mktv.test", OpenPakURL: "https://openpak.org",
		CoreURL: f.srv.URL, SSOSecret: "s3cret", SessionKey: strings.Repeat("k", 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	sess := signIn(t, s, f)

	w := do(s, "GET", "/me", nil, sess)
	if w.Code != 200 {
		t.Fatalf("/me status = %d", w.Code)
	}
	b := w.Body.String()
	for _, want := range []string{
		"<h3>Tournament standings</h3>",
		`href="/tournaments/77?season=3">Winter Cup</a> <span class="badge official">Official</span>`,
		"#4",
		">3<",
		"<b>62</b>",
		`href="/tournaments/88?season=1">Tournament 88</a>`,
		"1:45.000", // mk8d still renders despite 404 on /players/{id}/tournaments
	} {
		if !strings.Contains(b, want) {
			t.Errorf("/me missing %q in %s", want, b)
		}
	}
	if strings.Contains(b, "is not answering right now") {
		t.Errorf("/me must not mark mk8d down on 404 tournament standings")
	}
	if strings.Count(b, "Tournament standings") != 1 {
		t.Errorf("expected exactly 1 Tournament standings heading, got %d", strings.Count(b, "Tournament standings"))
	}
}

func TestTimeHTMLDataAbsLocaltimeAndOGImage(t *testing.T) {
	ts := time.Date(2026, 12, 15, 18, 30, 0, 0, time.UTC)
	if got := string(timeHTML(ts)); got != `<time datetime="2026-12-15T18:30:00Z" data-abs>2026-12-15 18:30 UTC</time>` {
		t.Errorf("timeHTML = %q", got)
	}
	if got := string(agoHTML(ts)); strings.Contains(got, "data-abs") {
		t.Errorf("agoHTML must not set data-abs: %q", got)
	}

	s := newSite(t, "")
	b := do(s, "GET", "/", nil).Body.String()
	if !strings.Contains(b, fmt.Sprintf(`<meta property="og:image" content="https://mktv.test/static/apple-touch-icon.png?v=%s">`, s.asset)) {
		t.Errorf("missing og:image with PublicURL: %s", b)
	}
	if !strings.Contains(b, fmt.Sprintf(`<script src="/static/localtime.js?v=%s" defer></script>`, s.asset)) {
		t.Errorf("missing localtime.js script tag: %s", b)
	}
	if js := do(s, "GET", "/static/localtime.js", nil); js.Code != 200 || !strings.Contains(js.Body.String(), "Intl.DateTimeFormat") {
		t.Errorf("localtime.js status=%d", js.Code)
	}

	cfg := testConfig(t)
	cfg.PublicURL = ""
	sNoPub, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(do(sNoPub, "GET", "/", nil).Body.String(), `property="og:image"`) {
		t.Errorf("og:image must be omitted when PublicURL is empty")
	}
}

func TestObjectComboAndLapsLabel(t *testing.T) {
	o := Object{
		CharacterName:  "Funky Kong",
		VehicleName:    "Flame Runner",
		DriftType:      "automatic",
		ControllerName: "Wii Wheel",
		LapsMs:         []int{40123, 39456, 39789},
	}
	if got := o.Combo(); got != "Funky Kong · Flame Runner · Automatic · Wii Wheel" {
		t.Errorf("Combo() = %q", got)
	}
	if got := o.LapsLabel(); got != "0:40.123 / 0:39.456 / 0:39.789" {
		t.Errorf("LapsLabel() = %q", got)
	}
	if got := (Object{LapsMs: []int{61005}}).LapsLabel(); got != "1:01.005" {
		t.Errorf("LapsLabel(>1m) = %q", got)
	}
	if got := (Object{}).LapsLabel(); got != "" {
		t.Errorf("empty LapsLabel() = %q", got)
	}
}

func TestCupsPaginationAndCap(t *testing.T) {
	var offsets []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tournaments" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("limit") != "100" {
			t.Errorf("limit = %q, want 100", r.URL.Query().Get("limit"))
		}
		off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		offsets = append(offsets, off)
		// Advertise 650 official cups so we verify the 5-page (500 cup) cap.
		var items []string
		for i := 0; i < 100; i++ {
			id := off + i + 1
			items = append(items, fmt.Sprintf(`{"id":%d,"name":"Cup %d","official":true,"participants":1,"season":1}`, id, id))
		}
		fmt.Fprintf(w, `{"total":650,"offset":%d,"limit":100,"items":[%s]}`, off, strings.Join(items, ","))
	}))
	defer srv.Close()

	s, err := New(Config{APIURL: srv.URL, OpenPakURL: "https://openpak.org"})
	if err != nil {
		t.Fatal(err)
	}
	w := do(s, "GET", "/cups", nil)
	if w.Code != 200 {
		t.Fatalf("/cups status = %d", w.Code)
	}
	if len(offsets) != 5 || offsets[0] != 0 || offsets[4] != 400 {
		t.Fatalf("offsets = %v, want [0 100 200 300 400]", offsets)
	}
	b := w.Body.String()
	if !strings.Contains(b, "Cup 500") || strings.Contains(b, "Cup 501") {
		t.Errorf("expected cups capped at 500")
	}
}

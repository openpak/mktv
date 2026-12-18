package site

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestGhostPages(t *testing.T) {
	for _, total := range []int{0, 10, 11, 25} {
		t.Run(strconv.Itoa(total), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/ghosts") {
					start, _ := strconv.Atoi(r.URL.Query().Get("offset"))
					var items []string
					for i := start; i < start+10 && i < total; i++ {
						items = append(items, fmt.Sprintf(`{"id":%d,"owner":"5"}`, i+1))
					}
					fmt.Fprintf(w, `{"total":%d,"items":[%s]}`, total, strings.Join(items, ","))
				} else {
					fmt.Fprint(w, `{"total":50,"rows":[]}`)
				}
			}))
			defer server.Close()
			s, err := New(Config{MK8DURL: server.URL, OpenPakURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			var combined string
			for pg := 1; pg == 1 || (pg-1)*10 < total; pg++ {
				w := do(s, "GET", fmt.Sprintf("/mk8d/courses/188?page=2&ghost_page=%d", pg), nil)
				b := w.Body.String()
				if w.Code != 200 || strings.Contains(b, fmt.Sprintf("page=2&amp;ghost_page=%d#ghosts", pg+1)) != (pg*10 < total) {
					t.Fatal(pg, w.Code, b)
				}
				combined += b
			}
			for id := 1; id <= total; id++ {
				if strings.Count(combined, fmt.Sprintf(`href="/mk8d/media/%d"`, id)) != 1 {
					t.Fatal("missing or duplicate", id)
				}
			}
		})
	}
}
func TestWiiProfiles(t *testing.T) {
	g := gameDefs()[3].Game
	p := Player{WFCUserID: "100", Profiles: []string{"7", "8"}}
	if !mine(&p, &g, "7") || !mine(&p, &g, "8") || mine(&p, &g, "9") || mine(&p, &g, "100") {
		t.Fatal("profile ownership")
	}
}
func TestTrackBoards(t *testing.T) {
	g := gameDefs()[1].Game
	tracks := map[int]int{}
	for n := 0; n < 192; n++ {
		tracks[g.trackID(n)]++
		if label := g.CourseName(n); strings.HasPrefix(label, " ·") || !strings.HasSuffix(label, "cc") {
			t.Fatal(n, label)
		}
	}
	if len(tracks) != 96 || g.CourseName(188) != "GCN Waluigi Stadium · 150cc" || g.CourseName(157) != "Wii Mushroom Gorge · 200cc" {
		t.Fatal("Deluxe tracks")
	}
	for id, count := range tracks {
		if count != 2 {
			t.Fatal(id, count)
		}
	}
}

func TestReadiness(t *testing.T) {
	for _, missing := range []string{"", "/api/v1/tournaments", "/api/v1/objects/9/body", "/api/v1/rankings/mario-kart-8-deluxe/188"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == missing {
				http.NotFound(w, r)
				return
			}
			switch r.URL.Path {
			case "/api/v1/courses":
				fmt.Fprint(w, `{"items":[{"course":188,"ranked":1,"ghosts":1}]}`)
			case "/api/v1/tournaments":
				fmt.Fprint(w, `{"items":[]}`)
			case "/api/v1/rankings/mario-kart-8-deluxe/188":
				fmt.Fprint(w, `{"rows":[{"score":123456}]}`)
			case "/api/v1/courses/188/ghosts":
				fmt.Fprint(w, `{"items":[{"id":9,"size":4}]}`)
			case "/api/v1/objects/9/body":
				fmt.Fprint(w, "data")
			default:
				http.NotFound(w, r)
			}
		}))
		s, err := New(Config{MK8DURL: server.URL, OpenPakURL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		w := do(s, "GET", "/readyz", nil)
		server.Close()
		if (w.Code == 200) != (missing == "") || (missing != "" && w.Code != 503) {
			t.Fatal(missing, w.Code)
		}
	}
}

func TestReadinessEmptyPublicRanksFallback(t *testing.T) {
	for _, tc := range []struct {
		name     string
		gameCode int
		gameBody string
		want     int
	}{
		{"fallback populated", 200, `{"total":1,"items":[{"rank":1,"player":"1","time":"1:20.000"}]}`, 200},
		{"fallback empty", 200, `{"total":0,"items":[]}`, 503},
		{"fallback error", 500, `{"error":"boom"}`, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/courses":
					fmt.Fprint(w, `{"items":[{"course":188,"ranked":1,"ghosts":0}]}`)
				case "/api/v1/tournaments":
					fmt.Fprint(w, `{"items":[]}`)
				case "/api/v1/rankings/mario-kart-8-deluxe/188":
					fmt.Fprint(w, `{"total":0,"rows":[]}`)
				case "/api/v1/courses/188/rankings":
					w.WriteHeader(tc.gameCode)
					fmt.Fprint(w, tc.gameBody)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			s, err := New(Config{MK8DURL: srv.URL, OpenPakURL: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			if w := do(s, "GET", "/readyz", nil); w.Code != tc.want {
				t.Fatalf("got %d, want %d (%s)", w.Code, tc.want, w.Body.String())
			}
		})
	}
}

func TestCourseViewEmptyPublicRanksFallback(t *testing.T) {
	for _, tc := range []struct {
		name     string
		gameCode int
		gameBody string
		wantText string
	}{
		{"uses game api", 200, `{"total":1,"items":[{"rank":1,"player":"42","time":"1:11.111"}]}`, "1:11.111"},
		{"keeps empty on 500", 500, `{"error":"down"}`, "Nobody has set a time here yet."},
		{"keeps empty on 501", 501, `{"error":"unsupported"}`, "Nobody has set a time here yet."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/rankings/mario-kart-8/4":
					fmt.Fprint(w, `{"total":0,"rows":[]}`)
				case "/api/v1/courses/4/rankings":
					w.WriteHeader(tc.gameCode)
					fmt.Fprint(w, tc.gameBody)
				case "/api/v1/courses/4/ghosts":
					fmt.Fprint(w, `{"total":0,"items":[]}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			s, err := New(Config{APIURL: srv.URL, OpenPakURL: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			w := do(s, "GET", "/courses/4", nil)
			if w.Code != 200 || !strings.Contains(w.Body.String(), tc.wantText) {
				t.Fatalf("got %d, want %q in %s", w.Code, tc.wantText, w.Body.String())
			}
		})
	}
}

func TestLegacyDeluxeSlots(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/courses":
			fmt.Fprint(w, `{"items":[{"course":0,"ghosts":3},{"course":188,"ranked":2}]}`)
		case "/api/v1/courses/0/ghosts":
			fmt.Fprint(w, `{"total":3,"items":[{"id":9,"course":0,"slot":188},{"id":11,"course":0,"slot":0},{"id":12,"course":0,"slot":188}]}`)
		default:
			fmt.Fprint(w, `{"rows":[]}`)
		}
	}))
	defer server.Close()
	s, err := New(Config{MK8DURL: server.URL, OpenPakURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 188} {
		w := do(s, "GET", fmt.Sprintf("/mk8d/courses/%d", n), nil)
		b := w.Body.String()
		if w.Code != 200 || strings.Contains(b, "/media/9") != (n == 188) || strings.Contains(b, "/media/12") != (n == 188) || strings.Contains(b, "/media/11") != (n == 0) {
			t.Fatal(n, w.Code, b)
		}
	}
}

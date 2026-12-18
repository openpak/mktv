package site

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"time"
)

type handler func(g *Game, w http.ResponseWriter, r *http.Request)

func (s *Site) bind(g *Game, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h(g, w, r) }
}

// routes registers one game's pages. Mario Kart 8 keeps the original top-level URLs
// (/highlights, /courses, /tournaments); the other games live under /{slug}/.
func (s *Site) routes(g *Game) {
	b := g.Base
	s.mux.HandleFunc("GET "+g.Home, s.bind(g, s.gameHome))
	s.mux.HandleFunc("GET "+b+"/courses", s.bind(g, s.courseList))
	s.mux.HandleFunc("GET "+b+"/courses/{course}", s.bind(g, s.courseView))
	if g.Highlights {
		s.mux.HandleFunc("GET "+b+"/highlights", s.bind(g, s.highlights))
		s.mux.HandleFunc("GET "+b+"/highlights/{id}", s.bind(g, s.highlight))
	}
	if g.Ghosts {
		s.mux.HandleFunc("GET "+b+"/ghosts", s.bind(g, s.ghosts))
	}
	if g.Ghosts || g.Highlights {
		s.mux.HandleFunc("GET "+b+"/media/{id}", s.bind(g, s.media))
	}
	if g.Tournaments {
		s.mux.HandleFunc("GET "+b+"/tournaments", s.bind(g, s.tournaments))
		s.mux.HandleFunc("GET "+b+"/tournaments/{id}", s.bind(g, s.tournament))
	}
}

func (s *Site) game(slug string) *Game {
	for _, g := range s.games {
		if g.Slug == slug {
			return g
		}
	}
	return nil
}

// --- pages ---

// home introduces the games. It makes no upstream call, so it is up whatever the servers do.
func (s *Site) home(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, nil, 200, "home", "Home", nil)
}

type gameHomeData struct {
	NoHighlights, NoTournaments bool
	Highlights                  []Object
	Courses                     []Course
	Tournaments                 []Tournament
	Contests                    []Contest
	CC                          string
	Stats                       struct{ Highlights, Ranked, Ghosts, Tournaments int }
}

func ccParam(r *http.Request) string {
	switch r.URL.Query().Get("cc") {
	case "150":
		return "150"
	case "200":
		return "200"
	default:
		return ""
	}
}

func matchesCC(g *Game, course int, cc string) bool {
	if g.Slug != "mk8d" || cc == "" {
		return true
	}
	_, class := deluxeTrack(course)
	return class == cc+"cc"
}

func mkwRegionParam(r *http.Request) string {
	v := r.URL.Query().Get("region")
	if v == "" || v == "0" {
		return ""
	}
	for _, reg := range mkwRegions {
		if reg.ID == v {
			return v
		}
	}
	return ""
}

func (s *Site) gameHome(g *Game, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var d gameHomeData
	cat, err := g.catalog(ctx)
	cs := cat.courses
	if err != nil {
		s.fail(w, r, g, err)
		return
	}
	if g.Slug == "mk8d" {
		d.CC = ccParam(r)
	}
	if d.CC != "" {
		for _, c := range cs {
			if matchesCC(g, c.Course, d.CC) {
				d.Courses = append(d.Courses, c)
			}
		}
	} else {
		d.Courses = cs
	}
	ranked := map[int]bool{}
	for _, c := range cs {
		if c.Ranked > 0 {
			ranked[g.trackID(c.Course)] = true
		}
		d.Stats.Ghosts += c.Ghosts
	}
	d.Stats.Ranked = len(ranked)
	if g.Highlights {
		hl, err := getList[Object](ctx, g.api, "/mktv?"+q(6, 0, ""))
		if err != nil {
			s.fail(w, r, g, err)
			return
		}
		d.NoHighlights = hl.Unsupported
		d.Highlights, d.Stats.Highlights = hl.Items, hl.Total
	}
	if g.Tournaments {
		if g.Slug == "mkw" {
			cs, err := getList[Contest](ctx, g.api, "/tournaments?"+q(5, 0, ""))
			if err != nil {
				s.fail(w, r, g, err)
				return
			}
			d.NoTournaments = cs.Unsupported
			d.Contests, d.Stats.Tournaments = cs.Items, cs.Total
		} else {
			ts, err := getList[Tournament](ctx, g.api, "/tournaments?"+q(5, 0, ""))
			if err != nil {
				s.fail(w, r, g, err)
				return
			}
			d.NoTournaments = ts.Unsupported
			sortTournaments(ts.Items, time.Now().UTC())
			d.Tournaments, d.Stats.Tournaments = ts.Items, ts.Total
		}
	}
	s.render(w, r, g, 200, "gamehome", g.Name, d)
}

type listData struct {
	Unsupported bool
	Items       []Object
	Total       int
	Pager       Pager
}

func (s *Site) highlights(g *Game, w http.ResponseWriter, r *http.Request) {
	pg := pageParam(r)
	p, err := getList[Object](r.Context(), g.api, "/mktv?"+q(pageSize, (pg-1)*pageSize, ""))
	if err != nil {
		s.fail(w, r, g, err)
		return
	}
	s.render(w, r, g, 200, "highlights", g.Name+" highlights", listData{p.Unsupported, p.Items, p.Total, pager(pg, p.Total, g.Base+"/highlights")})
}

func (s *Site) highlight(g *Game, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil {
		s.fail(w, r, g, errNotFound)
		return
	}
	o, err := get[Object](r.Context(), g.api, fmt.Sprintf("/objects/%d", id))
	if errors.Is(err, errUnsupported) {
		err = errNotFound
	}
	if err != nil {
		s.fail(w, r, g, err)
		return
	}
	s.render(w, r, g, 200, "highlight", fmt.Sprintf("Highlight %d", o.ID), o)
}

func (s *Site) courseList(g *Game, w http.ResponseWriter, r *http.Request) {
	cat, err := g.catalog(r.Context())
	cs := cat.courses
	if err != nil {
		s.fail(w, r, g, err)
		return
	}
	s.render(w, r, g, 200, "courses", g.Name+" courses", []Course(cs))
}

type courseData struct {
	Course     int
	Ranks      Page[Rank]
	Ghosts     Page[Object]
	Pager      Pager
	Offset     int
	Standing   *PlayerRank
	GhostPager Pager
	Region     string
	Regions    []mkwRegion
}

type userResults struct {
	Players []string     `json:"players"`
	Items   []PlayerRank `json:"items"`
}

func (g *Game) results(ctx context.Context, id string) (userResults, error) {
	if g.Slug == "mkw" {
		return get[userResults](ctx, g.api, "/users/"+id+"/rankings")
	}
	rows, err := get[items[PlayerRank]](ctx, g.api, "/players/"+id+"/rankings")
	return userResults{Items: rows}, err
}

func (s *Site) courseView(g *Game, w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("course"))
	if err != nil || n < 0 || n > 1<<20 {
		s.fail(w, r, g, errNotFound)
		return
	}
	pg := pageParam(r)
	ctx := r.Context()
	var region string
	var regions []mkwRegion
	if g.Slug == "mkw" {
		region = mkwRegionParam(r)
		regions = mkwRegions
	}
	d := courseData{Course: n, Offset: (pg - 1) * pageSize, Region: region, Regions: regions}
	if region != "" {
		// Regional Mario Kart Wii rankings come straight from the game API; publicRanks is worldwide.
		ranks, err := getList[Rank](ctx, g.api, fmt.Sprintf("/courses/%d/rankings?%s&region=%s", n, q(pageSize, d.Offset, ""), region))
		if err != nil {
			s.fail(w, r, g, err)
			return
		}
		d.Ranks = ranks
	} else {
		// The numbers come from the openpak.org rankings API, the same every OpenPak site shows; the
		// game's own read API answers when openpak.org fails or returns an empty list.
		pubRanks, pubErr := s.publicRanks(ctx, g, n, d.Offset)
		if pubErr != nil || (len(pubRanks.Items) == 0 && pubRanks.Total == 0) {
			fallback, fbErr := getList[Rank](ctx, g.api, fmt.Sprintf("/courses/%d/rankings?%s", n, q(pageSize, d.Offset, "")))
			if fbErr == nil && (pubErr != nil || !fallback.Unsupported) {
				d.Ranks = fallback
			} else if pubErr == nil {
				d.Ranks = pubRanks
			} else {
				s.fail(w, r, g, fbErr)
				return
			}
		} else {
			d.Ranks = pubRanks
		}
	}
	if g.Ghosts {
		ghostPage := pageNumber(r, "ghost_page")
		var cat catalog
		if g.Slug == "mk8d" {
			cat, err = g.catalog(ctx)
			if err != nil {
				s.fail(w, r, g, err)
				return
			}
		}
		if d.Ghosts, err = cat.ghosts(ctx, g, n, 10, (ghostPage-1)*10); err != nil {
			s.fail(w, r, g, err)
			return
		}
		ghostBase := fmt.Sprintf("%s/courses/%d?page=%d", g.Base, n, pg)
		if region != "" {
			ghostBase += "&region=" + region
		}
		d.GhostPager = listPager(ghostPage, d.Ghosts.Total, 10, ghostBase, "ghost_page", "#ghosts")
	}
	if p, ok := s.player(r); ok {
		if id := g.Identity(&p); id != "" {
			if result, err := g.results(ctx, id); err == nil {
				mine := result.Items
				for i := range mine {
					if mine[i].Course == n && (d.Standing == nil || mine[i].Rank < d.Standing.Rank) {
						d.Standing = &mine[i]
					}
				}
			}
		}
	}
	baseVals := url.Values{}
	if region != "" {
		baseVals.Set("region", region)
	}
	if gp := pageNumber(r, "ghost_page"); gp > 1 {
		baseVals.Set("ghost_page", strconv.Itoa(gp))
	}
	base := fmt.Sprintf("%s/courses/%d", g.Base, n)
	if enc := baseVals.Encode(); enc != "" {
		base += "?" + enc
	}
	d.Pager = pager(pg, d.Ranks.Total, base)
	s.render(w, r, g, 200, "course", g.CourseName(n), d)
}

type ghostGroup struct {
	Course int
	Total  int
	Items  []Object
}

// ghosts lists the uploaded ghosts, course by course: the API lists ghosts per course, so this
// asks for each course that has any (in parallel; the client caches).
func (s *Site) ghosts(g *Game, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cat, err := g.catalog(ctx)
	cs := cat.courses
	if err != nil {
		s.fail(w, r, g, err)
		return
	}
	var cc string
	if g.Slug == "mk8d" {
		cc = ccParam(r)
	}
	var (
		wg          sync.WaitGroup
		mu          sync.Mutex
		groups      []ghostGroup
		unsupported bool
		failed      error
	)
	sem := make(chan struct{}, 8)
	for _, c := range cs {
		if c.Ghosts == 0 || !matchesCC(g, c.Course, cc) {
			continue
		}
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			p, err := cat.ghosts(ctx, g, n, 10, 0)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = err
				return
			}
			if p.Unsupported {
				unsupported = true
				return
			}
			if len(p.Items) > 0 {
				groups = append(groups, ghostGroup{n, p.Total, p.Items})
			}
		}(c.Course)
	}
	wg.Wait()
	if failed != nil {
		s.fail(w, r, g, failed)
		return
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Course < groups[j].Course })
	s.render(w, r, g, 200, "ghosts", g.Name+" ghosts", struct {
		Unsupported bool
		Groups      []ghostGroup
		CC          string
	}{unsupported && len(groups) == 0, groups, cc})
}

func (s *Site) tournaments(g *Game, w http.ResponseWriter, r *http.Request) {
	pg := pageParam(r)
	base := g.Base + "/tournaments"
	if g.Slug == "mkw" {
		p, err := getList[Contest](r.Context(), g.api, "/tournaments?"+q(pageSize, (pg-1)*pageSize, ""))
		if err != nil {
			s.fail(w, r, g, err)
			return
		}
		s.render(w, r, g, 200, "contests", g.Name+" "+lower(g.TournamentsLabel), struct {
			Unsupported bool
			Items       []Contest
			Total       int
			Pager       Pager
		}{p.Unsupported, p.Items, p.Total, pager(pg, p.Total, base)})
		return
	}
	official := (g.Slug == "mk8" || g.Slug == "mk8d") && r.URL.Query().Get("official") == "true"
	query := q(pageSize, (pg-1)*pageSize, "")
	if official {
		query += "&official=true"
		base += "?official=true"
	}
	p, err := getList[Tournament](r.Context(), g.api, "/tournaments?"+query)
	if err != nil {
		s.fail(w, r, g, err)
		return
	}
	sortTournaments(p.Items, time.Now().UTC())
	s.render(w, r, g, 200, "tournaments", g.Name+" "+lower(g.TournamentsLabel), struct {
		Unsupported bool
		Items       []Tournament
		Total       int
		Pager       Pager
		Official    bool
	}{p.Unsupported, p.Items, p.Total, pager(pg, p.Total, base), official})
}

func lower(s string) string {
	switch s {
	case "Communities":
		return "communities"
	case "Competitions":
		return "competitions"
	default:
		return "tournaments"
	}
}

const (
	tournamentPageSize = 100
	cupsPageSize       = 100
	cupsMaxPages       = 5
)

type tournamentData struct {
	Tournament
	RequestedSeason int
	Pager           Pager
	ShowMyScore     bool
}

func (s *Site) tournament(g *Game, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 32)
	if err != nil {
		s.fail(w, r, g, errNotFound)
		return
	}
	if g.Slug == "mkw" {
		if id < 32 || id > 32767 {
			s.fail(w, r, g, errNotFound)
			return
		}
		c, err := get[Contest](r.Context(), g.api, fmt.Sprintf("/tournaments/%d", id))
		if errors.Is(err, errUnsupported) {
			err = errNotFound
		}
		if err != nil {
			s.fail(w, r, g, err)
			return
		}
		s.render(w, r, g, 200, "contest", fmt.Sprintf("Competition #%d", c.ID), c)
		return
	}
	pg := pageParam(r)
	vals := url.Values{
		"limit":  {strconv.Itoa(tournamentPageSize)},
		"offset": {strconv.Itoa((pg - 1) * tournamentPageSize)},
	}
	base := fmt.Sprintf("%s/tournaments/%d", g.Base, id)
	var reqSeason int
	if v := r.URL.Query().Get("season"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1<<20 {
			s.fail(w, r, g, errNotFound)
			return
		}
		reqSeason = n
		vals.Set("season", strconv.Itoa(n))
		base += "?season=" + strconv.Itoa(n)
	}
	var viewer *Player
	if g.Slug == "mk8" || g.Slug == "mk8d" {
		if p, ok := s.player(r); ok {
			viewer = &p
			if pid := g.Identity(&p); pid != "" {
				vals.Set("player", pid)
			}
		}
	}
	path := fmt.Sprintf("/tournaments/%d?%s", id, vals.Encode())
	t, err := get[Tournament](r.Context(), g.api, path)
	if errors.Is(err, errUnsupported) {
		err = errNotFound
	}
	if err != nil {
		s.fail(w, r, g, err)
		return
	}
	showMyScore := t.MyScore != nil
	if showMyScore {
		for _, sc := range t.Scores {
			if sc.Player == t.MyScore.Player || (viewer != nil && mine(viewer, g, sc.Player)) {
				showMyScore = false
				break
			}
		}
	}
	p := listPager(pg, t.TotalScores, tournamentPageSize, base, "page", "")
	s.render(w, r, g, 200, "tournament", g.TournamentTitle(t), tournamentData{Tournament: t, RequestedSeason: reqSeason, Pager: p, ShowMyScore: showMyScore})
}

type cupEntry struct {
	Game       *Game
	Tournament Tournament
	Status     string
}

type cupsData struct {
	Cups []cupEntry
	Down []string
}

func cupOrder(status string) int {
	switch status {
	case "Live":
		return 0
	case "Upcoming":
		return 1
	case "":
		return 2
	default:
		return 3
	}
}

func cupSortTime(t Tournament) time.Time {
	if t.Start != nil {
		return *t.Start
	}
	return t.Created
}

func sortTournaments(items []Tournament, now time.Time) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Official != items[j].Official {
			return items[i].Official
		}
		if !items[i].Official {
			return false
		}
		si, sj := items[i].StatusAt(now), items[j].StatusAt(now)
		oi, oj := cupOrder(si), cupOrder(sj)
		if oi != oj {
			return oi < oj
		}
		ti, tj := cupSortTime(items[i]), cupSortTime(items[j])
		if !ti.Equal(tj) {
			if si == "Upcoming" {
				return ti.Before(tj)
			}
			return ti.After(tj)
		}
		return items[i].ID > items[j].ID
	})
}

func (s *Site) cups(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		data cupsData
	)
	for _, g := range s.games {
		if !g.Tournaments || g.Slug == "mk7" || g.Slug == "mkw" {
			continue
		}
		wg.Add(1)
		go func(g *Game) {
			defer wg.Done()
			var items []Tournament
			for page := 0; page < cupsMaxPages; page++ {
				offset := page * cupsPageSize
				p, err := getList[Tournament](r.Context(), g.api, fmt.Sprintf("/tournaments?official=true&limit=%d&offset=%d", cupsPageSize, offset))
				if err != nil {
					log.Printf("mktv: cups %s: %v", g.Slug, err)
					mu.Lock()
					data.Down = append(data.Down, g.Name)
					mu.Unlock()
					return
				}
				items = append(items, p.Items...)
				if p.Unsupported || len(p.Items) == 0 || (p.Total > 0 && offset+len(p.Items) >= p.Total) || len(p.Items) < cupsPageSize {
					break
				}
			}
			mu.Lock()
			defer mu.Unlock()
			for _, t := range items {
				if !t.Official {
					continue
				}
				data.Cups = append(data.Cups, cupEntry{
					Game:       g,
					Tournament: t,
					Status:     t.StatusAt(now),
				})
			}
		}(g)
	}
	wg.Wait()
	sort.Slice(data.Down, func(i, j int) bool { return data.Down[i] < data.Down[j] })
	sort.Slice(data.Cups, func(i, j int) bool {
		oi, oj := cupOrder(data.Cups[i].Status), cupOrder(data.Cups[j].Status)
		if oi != oj {
			return oi < oj
		}
		ti, tj := cupSortTime(data.Cups[i].Tournament), cupSortTime(data.Cups[j].Tournament)
		if !ti.Equal(tj) {
			if data.Cups[i].Status == "Upcoming" {
				return ti.Before(tj)
			}
			return ti.After(tj)
		}
		if data.Cups[i].Game.Slug != data.Cups[j].Game.Slug {
			return data.Cups[i].Game.Slug < data.Cups[j].Game.Slug
		}
		return data.Cups[i].Tournament.ID > data.Cups[j].Tournament.ID
	})
	s.render(w, r, nil, 200, "cups", "Weekend Cups", data)
}

// media serves a thumbnail or ghost file from the game's store. Only what the API lists is
// reachable; images are images and everything else is a download.
func (s *Site) media(g *Game, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		s.fail(w, r, g, errNotFound)
		return
	}
	rec := &lazyWriter{ResponseWriter: w}
	if err := g.api.media(r.Context(), id, rec); err != nil && !rec.wrote {
		if errors.Is(err, errNotFound) {
			s.fail(w, r, g, errNotFound)
			return
		}
		log.Printf("mktv: media %d: %v", id, err)
		s.fail(w, r, g, err)
	}
}

type lazyWriter struct {
	http.ResponseWriter
	wrote bool
}

func (l *lazyWriter) Write(b []byte) (int, error) { l.wrote = true; return l.ResponseWriter.Write(b) }

func (s *Site) about(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, nil, 200, "about", "About", nil)
}

// --- your results ---

type meSection struct {
	NoHighlights bool
	Game         *Game
	ID           string // the visitor's player id for the game; "" = no console linked
	Ranks        []PlayerRank
	Tournaments  []PlayerTournament
	Highlights   []Object
	Down         bool // the game's server did not answer
}

// me is "Your results": one section per offered game, by the player id the account carries for it.
func (s *Site) me(w http.ResponseWriter, r *http.Request) {
	p, ok := s.player(r)
	if !ok {
		if !s.signInOn() {
			s.fail(w, r, nil, errNotFound)
			return
		}
		http.Redirect(w, r, "/auth/login?next=/me", http.StatusSeeOther)
		return
	}
	secs := make([]meSection, len(s.games))
	var wg sync.WaitGroup
	for i, g := range s.games {
		secs[i] = meSection{Game: g, ID: g.Identity(&p)}
		if secs[i].ID == "" {
			continue
		}
		wg.Add(1)
		go func(sec *meSection) {
			defer wg.Done()
			g := sec.Game
			rk, err := g.results(r.Context(), sec.ID)
			if errors.Is(err, errNotFound) || errors.Is(err, errUnsupported) {
				err = nil
			}
			if err != nil {
				log.Printf("mktv: me %s: %v", g.Slug, err)
				sec.Down = true
				return
			}
			sec.Ranks = rk.Items
			if g.Slug == "mk8" || g.Slug == "mk8d" {
				if ts, err := getList[PlayerTournament](r.Context(), g.api, "/players/"+sec.ID+"/tournaments?limit=50"); err != nil {
					log.Printf("mktv: me %s tournaments: %v", g.Slug, err)
				} else if !ts.Unsupported {
					sec.Tournaments = ts.Items
				}
			}
			if g.Highlights {
				hl, err := getList[Object](r.Context(), g.api, "/mktv?"+q(20, 0, sec.ID))
				if err != nil {
					log.Printf("mktv: me %s: %v", g.Slug, err)
					sec.Down = true
					return
				}
				sec.NoHighlights = hl.Unsupported
				sec.Highlights = hl.Items
			}
		}(&secs[i])
	}
	wg.Wait()
	s.render(w, r, nil, 200, "me", "Your results", secs)
}

// rankingsAnswer is the part of GET /api/v1/rankings/{slug}/{board} the site reads.
type rankingsAnswer struct {
	Total  int `json:"total"`
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
	Rows   []struct {
		Rank      int       `json:"rank"`
		AccountID string    `json:"account_id"`
		Name      string    `json:"name"`
		Score     int64     `json:"score"`
		Display   string    `json:"display"`
		UpdatedAt time.Time `json:"updated_at"`
	} `json:"rows"`
}

// publicRanks is one course's ranking from openpak.org's public rankings API, with the players'
// names it resolved. A course nobody has set a time on is an empty page.
func (s *Site) publicRanks(ctx context.Context, g *Game, course, offset int) (Page[Rank], error) {
	out, err := get[rankingsAnswer](ctx, s.pub, fmt.Sprintf("/rankings/%s/%d?%s", g.RankingsSlug, course, q(pageSize, offset, "")))
	if err != nil {
		return Page[Rank]{}, err
	}
	p := Page[Rank]{Total: out.Total, Offset: out.Offset, Limit: out.Limit}
	for _, r := range out.Rows {
		p.Items = append(p.Items, Rank{Rank: r.Rank, Player: r.AccountID, Name: r.Name, TimeMS: r.Score, Time: r.Display, Updated: r.UpdatedAt})
	}
	return p, nil
}

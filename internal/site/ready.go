package site

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

// Coalesce probes so a public check cannot trigger unlimited replay downloads.
type readiness struct {
	sync.Mutex
	until time.Time
	ok    bool
}

func (s *Site) ready(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p := &s.probe
	p.Lock()
	defer p.Unlock()
	if time.Now().After(p.until) {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		p.ok = true
		for _, g := range s.games {
			if !s.readyGame(ctx, g) {
				p.ok = false
				break
			}
		}
		p.until = time.Now().Add(45 * time.Second)
	}
	if !p.ok {
		http.Error(w, "game data unavailable", 503)
		return
	}
	fmt.Fprintf(w, "ok %d games\n", len(s.games))
}

func (s *Site) readyGame(ctx context.Context, g *Game) bool {
	cat, err := g.catalog(ctx)
	if err != nil {
		log.Printf("mktv: ready %s catalog: %v", g.Slug, err)
		return false
	}
	if g.Tournaments {
		if _, err := get[Page[json.RawMessage]](ctx, g.api, "/tournaments?limit=1"); err != nil {
			log.Printf("mktv: ready %s tournaments: %v", g.Slug, err)
			return false
		}
	}
	if g.Highlights {
		if _, err := get[Page[Object]](ctx, g.api, "/mktv?limit=1"); err != nil {
			log.Printf("mktv: ready %s highlights: %v", g.Slug, err)
			return false
		}
	}
	var ranked, ghost bool
	for _, c := range cat.courses {
		if !ranked && c.Ranked > 0 {
			ranks, err := s.publicRanks(ctx, g, c.Course, 0)
			if err != nil {
				log.Printf("mktv: ready %s public ranks course %d: %v", g.Slug, c.Course, err)
				return false
			}
			if len(ranks.Items) == 0 {
				fb, fbErr := get[Page[Rank]](ctx, g.api, fmt.Sprintf("/courses/%d/rankings?limit=1", c.Course))
				if fbErr != nil {
					log.Printf("mktv: ready %s ranks course %d: public empty, fallback failed: %v", g.Slug, c.Course, fbErr)
					return false
				}
				if len(fb.Items) == 0 {
					log.Printf("mktv: ready %s ranks course %d: empty in public and game API", g.Slug, c.Course)
					return false
				}
			}
			ranked = true
		}
		if !ghost && c.Ghosts > 0 {
			page, err := cat.ghosts(ctx, g, c.Course, 1, 0)
			if err != nil {
				log.Printf("mktv: ready %s ghosts course %d: %v", g.Slug, c.Course, err)
				return false
			}
			if len(page.Items) == 0 {
				log.Printf("mktv: ready %s ghosts course %d: empty", g.Slug, c.Course)
				return false
			}
			o := page.Items[0]
			sink := &probeBody{header: make(http.Header)}
			if err := g.api.media(ctx, o.ID, sink); err != nil {
				log.Printf("mktv: ready %s media %d: %v", g.Slug, o.ID, err)
				return false
			}
			if sink.n == 0 || (o.Size > 0 && sink.n != o.Size) || sink.header.Get("Content-Disposition") == "" {
				log.Printf("mktv: ready %s media %d: invalid body (got %d bytes, want %d, disposition %q)", g.Slug, o.ID, sink.n, o.Size, sink.header.Get("Content-Disposition"))
				return false
			}
			ghost = true
		}
		if ranked && ghost {
			break
		}
	}
	return true
}

type probeBody struct {
	header http.Header
	n      int64
}

func (b *probeBody) Header() http.Header            { return b.header }
func (b *probeBody) WriteHeader(int)                {}
func (b *probeBody) Write(data []byte) (int, error) { b.n += int64(len(data)); return len(data), nil }

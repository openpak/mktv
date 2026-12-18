package site

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

// These mirror the JSON of the mario-kart-8 read API (nex repo, titles/mario-kart-8/api.go).

type Object struct {
	ID        uint64   `json:"id"`
	Owner     string   `json:"owner"`
	OwnerName string   `json:"owner_name,omitempty"`
	Name      string   `json:"name"`
	Size      int64    `json:"size"`
	DataType  int      `json:"data_type"`
	Slot      *int     `json:"slot"`
	Tags      []string `json:"tags"`
	MetaSize  int      `json:"meta_size"`
	MetaHex   string   `json:"meta_hex"`
	Thumbnail *uint64  `json:"thumbnail"`
	Rating    *struct {
		Total int64 `json:"total"`
		Count int64 `json:"count"`
	} `json:"rating"`
	YouTubeID string    `json:"youtube_id"`
	Created   time.Time `json:"created"`
	Updated   time.Time `json:"updated"`
	// Optional ghost fields.
	Course         *int   `json:"course"`
	TimeMS         int64  `json:"time_ms"`
	Time           string `json:"time"`
	CharacterName  string `json:"character_name,omitempty"`
	VehicleName    string `json:"vehicle_name,omitempty"`
	ControllerName string `json:"controller_name,omitempty"`
	DriftType      string `json:"drift_type,omitempty"`
	LapsMs         []int  `json:"laps_ms,omitempty"`
}

// Combo returns a compact driver/vehicle/drift/controller summary when present (Mario Kart Wii).
func (o Object) Combo() string {
	var parts []string
	if o.CharacterName != "" {
		parts = append(parts, o.CharacterName)
	}
	if o.VehicleName != "" {
		parts = append(parts, o.VehicleName)
	}
	switch strings.ToLower(o.DriftType) {
	case "manual":
		parts = append(parts, "Manual")
	case "automatic":
		parts = append(parts, "Automatic")
	case "":
	default:
		parts = append(parts, o.DriftType)
	}
	if o.ControllerName != "" {
		parts = append(parts, o.ControllerName)
	}
	return strings.Join(parts, " · ")
}

// LapsLabel formats per-lap millisecond splits (for example "0:40.123 / 0:39.456 / 0:39.789"),
// returning "" when no lap times are present.
func (o Object) LapsLabel() string {
	if len(o.LapsMs) == 0 {
		return ""
	}
	parts := make([]string, len(o.LapsMs))
	for i, ms := range o.LapsMs {
		if ms < 0 {
			ms = 0
		}
		parts[i] = fmt.Sprintf("%d:%02d.%03d", ms/60000, (ms/1000)%60, ms%1000)
	}
	return strings.Join(parts, " / ")
}

type Rank struct {
	Rank    int       `json:"rank"`
	Player  string    `json:"player"`
	Name    string    `json:"name"` // display name when the game stores one (Mario Kart Wii: the Mii name)
	TimeMS  int64     `json:"time_ms"`
	Time    string    `json:"time"`
	Updated time.Time `json:"updated"`
	Ghost   uint64    `json:"ghost,omitempty"`
}

type Course struct {
	Course int `json:"course"`
	Ranked int `json:"ranked"`
	Ghosts int `json:"ghosts"`
}

type PlayerRank struct {
	Player string `json:"player,omitempty"`
	Course int    `json:"course"`
	Rank   int    `json:"rank"`
	Of     int    `json:"of"`
	Time   string `json:"time"`
}

type Score struct {
	Rank    int       `json:"rank"`
	Player  string    `json:"player"`
	Name    string    `json:"name,omitempty"`
	Score   int64     `json:"score"`
	Team    int       `json:"team"`
	Updated time.Time `json:"updated"`
}

type Tournament struct {
	ID            uint32     `json:"id"`
	Owner         string     `json:"owner"`
	OwnerName     string     `json:"owner_name,omitempty"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	Code          string     `json:"community_code"`
	Official      bool       `json:"official,omitempty"`
	RepeatType    int        `json:"repeat_type,omitempty"`
	GamesetNum    int        `json:"gameset_num,omitempty"`
	IconType      int        `json:"icon_type,omitempty"`
	BattleTime    int        `json:"battle_time,omitempty"`
	RedTeam       string     `json:"red_team,omitempty"`
	BlueTeam      string     `json:"blue_team,omitempty"`
	StartDaytime  int        `json:"start_daytime,omitempty"`
	StartTime     int        `json:"start_time,omitempty"`
	EndDaytime    int        `json:"end_daytime,omitempty"`
	EndTime       int        `json:"end_time,omitempty"`
	Attributes    []int64    `json:"attributes,omitempty"`
	TeamScores    []int64    `json:"team_scores,omitempty"`
	Start         *time.Time `json:"start"`
	End           *time.Time `json:"end"`
	Participants  int64      `json:"participants"`
	Season        int64      `json:"season"`
	CurrentSeason int64      `json:"current_season,omitempty"`
	TotalScores   int        `json:"total_scores,omitempty"`
	Created       time.Time  `json:"created"`
	Scores        []Score    `json:"scores"`
	MyScore       *Score     `json:"my_score,omitempty"`
}

// PlayerTournament is one tournament standing returned by GET /players/{pid}/tournaments.
type PlayerTournament struct {
	ID       uint32    `json:"id"`
	Name     string    `json:"name"`
	Official bool      `json:"official,omitempty"`
	Season   int64     `json:"season"`
	Rank     int       `json:"rank"`
	Score    int64     `json:"score"`
	Team     int       `json:"team,omitempty"`
	Updated  time.Time `json:"updated"`
}

// Contest mirrors wfc-race's Mario Kart Wii competition payload (GET /api/mkw/v1/tournaments).
type Contest struct {
	ID       int       `json:"id"`
	Ranked   int       `json:"ranked"`
	BestMS   int       `json:"best_ms"`
	Best     string    `json:"best"`
	Updated  time.Time `json:"updated"`
	Rankings []Rank    `json:"rankings,omitempty"`
}

// FormattedCode returns a 12-digit ASCII community code grouped as XXXX-XXXX-XXXX,
// leaving other values unchanged.
func (t Tournament) FormattedCode() string {
	if len(t.Code) != 12 {
		return t.Code
	}
	for i := 0; i < len(t.Code); i++ {
		if t.Code[i] < '0' || t.Code[i] > '9' {
			return t.Code
		}
	}
	return t.Code[0:4] + "-" + t.Code[4:8] + "-" + t.Code[8:12]
}

// Status reports "Upcoming", "Live", or "Ended" when timestamps are present, or "" otherwise.
func (t Tournament) Status() string {
	return t.StatusAt(time.Now().UTC())
}

// StatusAt reports the tournament lifecycle status at a reference time.
func (t Tournament) StatusAt(now time.Time) string {
	if t.Start == nil && t.End == nil {
		return ""
	}
	if t.End != nil && !now.Before(*t.End) {
		return "Ended"
	}
	if t.Start != nil && now.Before(*t.Start) {
		return "Upcoming"
	}
	return "Live"
}

// StatusClass returns the CSS class suffix for Status.
func (t Tournament) StatusClass() string {
	return strings.ToLower(t.Status())
}

// RepeatLabel returns a human-readable recurrence label.
func (t Tournament) RepeatLabel() string {
	switch t.RepeatType {
	case 0:
		if t.Official || t.Start != nil || t.End != nil {
			return "One-off"
		}
		return ""
	case 1:
		return "Weekly"
	case 2:
		return "Daily"
	case 3:
		return "One-off"
	default:
		return fmt.Sprintf("Recurring (%d)", t.RepeatType)
	}
}

// GamesetLabel returns a human-readable race-count label for verified gameset_num
// values. MK8 and MK8D store an enum index (5 = 12 races) rather than a literal
// count; 12 is kept for legacy cups that store the literal race count.
func (t Tournament) GamesetLabel() string {
	switch t.GamesetNum {
	case 2:
		return "4 races"
	case 5, 12:
		return "12 races"
	default:
		return ""
	}
}

// HasTeams reports whether team names or non-zero team totals are available.
func (t Tournament) HasTeams() bool {
	if t.RedTeam != "" || t.BlueTeam != "" {
		return true
	}
	return len(t.TeamScores) >= 2 && (t.TeamScores[0] > 0 || t.TeamScores[1] > 0)
}

func (t Tournament) RedLabel() string {
	if t.RedTeam != "" {
		return t.RedTeam
	}
	return "Red team"
}

func (t Tournament) BlueLabel() string {
	if t.BlueTeam != "" {
		return t.BlueTeam
	}
	return "Blue team"
}

func (t Tournament) RedScore() int64 {
	if len(t.TeamScores) > 0 {
		return t.TeamScores[0]
	}
	return 0
}

func (t Tournament) BlueScore() int64 {
	if len(t.TeamScores) > 1 {
		return t.TeamScores[1]
	}
	return 0
}

func (t Tournament) TeamLabel(teamID int) string {
	switch teamID {
	case 0:
		return t.RedLabel()
	case 1:
		return t.BlueLabel()
	default:
		return fmt.Sprintf("Team %d", teamID)
	}
}

// RuleBadges returns labels for strictly verified tournament attribute values.
// Unverified or unknown values are omitted.
func (t Tournament) RuleBadges(slug string) []string {
	a := t.Attributes
	if len(a) == 0 {
		return nil
	}
	var out []string
	switch slug {
	case "mk8":
		// Live MK8 (Wii U) capture and nex verifyTournament: a[1] is mode (3 = 150cc
		// Grand Prix), a[2] is the Wii U courses/DLC slot, a[4] is teams (1 = No Teams,
		// 2 = Team Game), and a[5] is vehicles (sole {1,2,3} enum; 1 = All Vehicles).
		if len(a) > 1 && a[1] == 3 {
			out = append(out, "150cc Grand Prix")
		}
		if len(a) > 4 {
			switch a[4] {
			case 1:
				out = append(out, "No Teams")
			case 2:
				out = append(out, "Team Game")
			}
		}
		if len(a) > 5 && a[5] == 1 {
			out = append(out, "All Vehicles")
		}
	case "mk8d":
		if len(a) > 1 && a[1] == 3 {
			out = append(out, "150cc Grand Prix")
		}
		if len(a) > 3 {
			switch a[3] {
			case 1:
				out = append(out, "No Teams")
			case 2:
				out = append(out, "Team Game")
			}
		}
		if len(a) > 4 && a[4] == 1 {
			out = append(out, "All Vehicles")
		}
		if len(a) > 5 {
			switch a[5] {
			case 1:
				out = append(out, "No Smart Steering")
			case 2:
				out = append(out, "Smart Steering OK")
			}
		}
	}
	return out
}

type Page[T any] struct {
	Unsupported bool `json:"-"`
	Total       int  `json:"total"`
	Offset      int  `json:"offset"`
	Limit       int  `json:"limit"`
	Items       []T  `json:"items"`
}

var (
	errNotFound = errors.New("not found")
	// A 501 can mean the game server has no object store.
	errUnsupported = errors.New("not supported")
)

// items reads a list that is either {"items":[...]} or a bare [...] (the contract allows both).
type items[T any] []T

func (l *items[T]) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '[' {
		return json.Unmarshal(b, (*[]T)(l))
	}
	var o struct {
		Items []T `json:"items"`
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return err
	}
	*l = o.Items
	return nil
}

// apiClient reads the title's API, with a short cache so a busy page costs the game server
// one query per path per few seconds.
type apiClient struct {
	base   string
	prefix string // /api/v1, or /api/mkw/v1 for Mario Kart Wii
	key    string // sent as X-WFC-Internal-Key when set
	http   *http.Client
	ttl    time.Duration

	mu       sync.Mutex
	cache    map[string]cached
	inflight map[string]*inflightCall
}

type cached struct {
	at   time.Time
	body []byte
}

type inflightCall struct {
	done chan struct{}
	body []byte
	err  error
}

func newAPIClient(base, prefix, key string) *apiClient {
	return &apiClient{
		base:     base,
		prefix:   prefix,
		key:      key,
		http:     &http.Client{Timeout: 6 * time.Second},
		ttl:      10 * time.Second,
		cache:    map[string]cached{},
		inflight: map[string]*inflightCall{},
	}
}

func (c *apiClient) raw(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if e, ok := c.cache[path]; ok && time.Since(e.at) < c.ttl {
		c.mu.Unlock()
		return e.body, nil
	}
	if c.inflight == nil {
		c.inflight = map[string]*inflightCall{}
	}
	call, ok := c.inflight[path]
	if !ok {
		call = &inflightCall{done: make(chan struct{})}
		c.inflight[path] = call
		go c.fetch(ctx, path, call)
	}
	c.mu.Unlock()
	select {
	case <-call.done:
		return call.body, call.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *apiClient) fetch(ctx context.Context, path string, call *inflightCall) {
	defer func() {
		c.mu.Lock()
		delete(c.inflight, path)
		if call.err == nil {
			now := time.Now()
			if len(c.cache) > 512 {
				for k, v := range c.cache {
					if now.Sub(v.at) >= c.ttl {
						delete(c.cache, k)
					}
				}
				if len(c.cache) > 512 {
					c.cache = map[string]cached{}
				}
			}
			if c.cache == nil {
				c.cache = map[string]cached{}
			}
			c.cache[path] = cached{now, call.body}
		}
		c.mu.Unlock()
		close(call.done)
	}()
	timeout := c.http.Timeout
	if timeout <= 0 {
		timeout = 6 * time.Second
	}
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(fctx, http.MethodGet, c.base+c.prefix+path, nil)
	if err != nil {
		call.err = err
		return
	}
	if c.key != "" {
		req.Header.Set("X-WFC-Internal-Key", c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		call.err = err
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		call.err = err
		return
	}
	switch {
	case resp.StatusCode == http.StatusBadRequest, resp.StatusCode == http.StatusNotFound:
		call.err = errNotFound
	case resp.StatusCode == http.StatusNotImplemented:
		call.err = errUnsupported
	case resp.StatusCode != http.StatusOK:
		call.err = fmt.Errorf("api %s: %s", path, resp.Status)
	default:
		call.body = body
	}
}

func get[T any](ctx context.Context, c *apiClient, path string) (T, error) {
	var out T
	b, err := c.raw(ctx, path)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out)
}

// Distinguish missing endpoints from successful empty lists.
func getList[T any](ctx context.Context, c *apiClient, path string) (Page[T], error) {
	p, err := get[Page[T]](ctx, c, path)
	if errors.Is(err, errNotFound) || errors.Is(err, errUnsupported) {
		return Page[T]{Unsupported: true}, nil
	}
	return p, err
}

func q(limit, offset int, owner string) string {
	v := url.Values{"limit": {fmt.Sprint(limit)}, "offset": {fmt.Sprint(offset)}}
	if owner != "" {
		v.Set("owner", owner)
	}
	return v.Encode()
}

// media streams an object body (thumbnail or ghost) from the API to w. Images pass through as
// images; everything else is forced to a download so it is never rendered as a page.
func (c *apiClient) media(ctx context.Context, id uint64, w http.ResponseWriter) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s%s/objects/%d/body", c.base, c.prefix, id), nil)
	if err != nil {
		return err
	}
	if c.key != "" {
		req.Header.Set("X-WFC-Internal-Key", c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest, http.StatusNotFound, http.StatusNotImplemented:
		return errNotFound
	default:
		return fmt.Errorf("api media: %s", resp.Status)
	}
	ct := resp.Header.Get("Content-Type")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if strings.HasPrefix(ct, "image/png") || strings.HasPrefix(ct, "image/jpeg") {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, attachmentFilename(resp.Header.Get("Content-Disposition"), id)))
	}
	if v := resp.Header.Get("Content-Length"); v != "" {
		w.Header().Set("Content-Length", v)
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

var safeFilename = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func attachmentFilename(cd string, id uint64) string {
	if cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			if raw := params["filename"]; raw != "" {
				base := path.Base(strings.ReplaceAll(raw, `\`, `/`))
				if safeFilename.MatchString(base) {
					return base
				}
			}
		}
	}
	return fmt.Sprintf("ghost-%d.bin", id)
}

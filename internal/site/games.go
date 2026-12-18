package site

import (
	"fmt"
	"strconv"
)

// Game is one Mario Kart title the site can show. A game is offered only when its read API
// address is configured.
type Game struct {
	Slug                            string // mk8, mk8d, mk7, mkw
	RankingsSlug                    string // the game's slug in the openpak.org rankings API
	Name                            string // Mario Kart 8 Deluxe
	Console                         string // Switch (the switcher label)
	Home                            string // /mk8d
	Base                            string // "" for Mario Kart 8 (its pages keep the original URLs), /mk8d for the others
	Intro                           string // one sentence for the home card
	Highlights, Ghosts, Tournaments bool
	TournamentsLabel                string // Tournaments, Communities, or Competitions
	Count                           int    // courses in the game
	Names                           []string

	api   *apiClient
	names map[int]string // from the optional courses file, wins over Names
	// ident picks the visitor's player id for this game out of the signed-in player.
	ident func(Player) string
}

// gameDef is the fixed description of a game; New fills in the API client.
type gameDef struct {
	Game
	prefix string
}

// The course tables are FACTS only where marked. Counts: Mario Kart 8 (Wii U) has 48 courses (32 on
// the disc, 16 from the two DLC packs), Mario Kart 8 Deluxe has 96 (48 on the disc, 48 from the
// Booster Course Pass), Mario Kart 7 has 32 (8 cups of 4) and Mario Kart Wii has 32 (8 cups of 4).
//
// Names: Mario Kart 8 (48 tracks) and Mario Kart 8 Deluxe (96 tracks, with separate 150cc and
// 200cc boards per track) come from the NintendoClients category tables in tracks.go. Mario Kart
// Wii uses wfc-common's leaderboard course ids (platforms/wii-ds/infra/wfc-common/common/mario_kart_wii.go,
// 0x00 Mario Circuit to 0x1F GBA Shy Guy Beach). Mario Kart 7 uses internal track order pending
// confirmation from a console ranking (docs/gaps.md). Unknown ids stay "Course N".
// MKTV_COURSES_FILE and MKTV_<GAME>_COURSES_FILE override any entry.
var mkwCourses = []string{
	"Mario Circuit", "Moo Moo Meadows", "Mushroom Gorge", "Grumble Volcano", "Toad's Factory", "Coconut Mall",
	"DK Summit", "Wario's Gold Mine", "Luigi Circuit", "Daisy Circuit", "Moonview Highway", "Maple Treeway",
	"Bowser's Castle", "Rainbow Road", "Dry Dry Ruins", "Koopa Cape", "GCN Peach Beach", "GCN Mario Circuit",
	"GCN Waluigi Stadium", "GCN DK Mountain", "DS Yoshi Falls", "DS Desert Hills", "DS Peach Gardens",
	"DS Delfino Square", "SNES Mario Circuit 3", "SNES Ghost Valley 2", "N64 Mario Raceway", "N64 Sherbet Land",
	"N64 Bowser's Castle", "N64 DK's Jungle Parkway", "GBA Bowser Castle 3", "GBA Shy Guy Beach",
}

// mkwRegion mirrors MarioKartWiiLeaderboardRegionId (0=Worldwide..7=China) in wfc-common.
type mkwRegion struct {
	ID   string // "" represents Worldwide (0)
	Name string
}

var mkwRegions = []mkwRegion{
	{ID: "", Name: "Worldwide"},
	{ID: "1", Name: "Japan"},
	{ID: "2", Name: "United States"},
	{ID: "3", Name: "Europe"},
	{ID: "4", Name: "Australia"},
	{ID: "5", Name: "Taiwan"},
	{ID: "6", Name: "Korea"},
	{ID: "7", Name: "China"},
}

func gameDefs() []gameDef {
	return []gameDef{
		{Game: Game{Slug: "mk8", RankingsSlug: "mario-kart-8", Name: "Mario Kart 8", Console: "Wii U", Home: "/mk8", Base: "",
			Intro:      "Mario Kart TV highlights, time-trial rankings, ghosts and community tournaments.",
			Highlights: true, Ghosts: true, Tournaments: true, TournamentsLabel: "Tournaments", Count: 48,
			ident: func(p Player) string { return p.PID }}, prefix: "/api/v1"},
		{Game: Game{Slug: "mk8d", RankingsSlug: "mario-kart-8-deluxe", Name: "Mario Kart 8 Deluxe", Console: "Switch", Home: "/mk8d", Base: "/mk8d",
			Intro:  "Time-trial rankings, ghosts and tournaments.",
			Ghosts: true, Tournaments: true, TournamentsLabel: "Tournaments", Count: 96,
			ident: func(p Player) string { return p.SwitchPID }}, prefix: "/api/v1"},
		{Game: Game{Slug: "mk7", RankingsSlug: "mario-kart-7", Name: "Mario Kart 7", Console: "3DS", Home: "/mk7", Base: "/mk7",
			Intro:  "Time-trial rankings, ghosts and communities.",
			Ghosts: true, Tournaments: true, TournamentsLabel: "Communities", Count: 32, Names: mk7Tracks,
			ident: func(p Player) string { return p.N3DSPID() }}, prefix: "/api/v1"},
		{Game: Game{Slug: "mkw", RankingsSlug: "mario-kart-wii", Name: "Mario Kart Wii", Console: "Wii", Home: "/mkw", Base: "/mkw",
			Intro:  "Worldwide time-trial rankings and ghosts for all 32 courses, plus competitions.",
			Ghosts: true, Tournaments: true, TournamentsLabel: "Competitions", Count: 32, Names: mkwCourses,
			ident: func(p Player) string { return p.WFCUserID }}, prefix: "/api/mkw/v1"},
	}
}

// CourseName is the course's name, or "Course N" where the id to course mapping is not documented.
func (g *Game) CourseName(n int) string {
	if name, ok := g.names[n]; ok {
		return name
	}
	if g.Slug == "mk8" && n >= 16 && n < 64 {
		if n == 52 {
			return "Animal Crossing"
		}
		return baseTracks[n-16]
	}
	if g.Slug == "mk8d" {
		if n == 65535 {
			return "Unassigned ghosts"
		}
		if id, cc := deluxeTrack(n); cc != "" {
			if id < 48 {
				return baseTracks[id] + " · " + cc
			}
			return boosterTracks[id] + " · " + cc
		}
	}
	if n >= 0 && n < len(g.Names) {
		return g.Names[n]
	}
	return "Course " + strconv.Itoa(n)
}

// TournamentTitle returns the tournament name, or a numbered fallback when empty.
func (g *Game) TournamentTitle(t Tournament) string {
	if t.Name != "" {
		return t.Name
	}
	if g != nil && g.Slug == "mk7" {
		return fmt.Sprintf("Community %d", t.ID)
	}
	return fmt.Sprintf("Tournament %d", t.ID)
}

// Identity is the visitor's player id for this game, "" when the account has none linked.
func (g *Game) Identity(p *Player) string {
	if p == nil {
		return ""
	}
	return g.ident(*p)
}

package site

// The base tracks share Wii U category order, starting at 16 on Wii U.
// Deluxe puts 200cc base boards 64 above 150cc and pairs DLC boards.
// See the NintendoClients Mario Kart 8 and Mario Kart 8 Deluxe category tables.
var baseTracks = [...]string{
	"Mario Circuit",
	"Thwomp Ruins",
	"Toad Harbor",
	"Sweet Sweet Canyon",
	"Twisted Mansion",
	"Shy Guy Falls",
	"Bone-Dry Dunes",
	"Cloudtop Cruise",
	"Mount Wario",
	"Electrodrome",
	"Sunshine Airport",
	"Mario Kart Stadium",
	"Water Park",
	"Dolphin Shoals",
	"Bowser's Castle",
	"Rainbow Road",
	"3DS DK Jungle",
	"Wii Moo Moo Meadows",
	"N64 Royal Raceway",
	"N64 Toad's Turnpike",
	"DS Cheep Cheep Beach",
	"GCN Sherbet Land",
	"GBA Mario Circuit",
	"3DS Music Park",
	"Wii Grumble Volcano",
	"SNES Donut Plains 3",
	"GCN Dry Dry Desert",
	"3DS Piranha Plant Slide",
	"DS Tick-Tock Clock",
	"N64 Yoshi Valley",
	"DS Wario Stadium",
	"N64 Rainbow Road",
	"Super Bell Subway",
	"Mute City",
	"Dragon Driftway",
	"Hyrule Circuit",
	"Animal Crossing (Spring)",
	"Excitebike Arena",
	"Wild Woods",
	"Ice Ice Outpost",
	"GCN Yoshi Circuit",
	"Wii Wario's Gold Mine",
	"SNES Rainbow Road",
	"GBA Ribbon Road",
	"3DS Neo Bowser City",
	"GCN Baby Park",
	"GBA Cheese Land",
	"Big Blue",
}
var boosterTracks = map[int]string{
	48:  "Tour Athens Dash",
	50:  "GCN Daisy Cruiser",
	52:  "Wii Moonview Highway",
	54:  "Tour Squeaky Clean Sprint",
	56:  "Tour Los Angeles Laps",
	58:  "GBA Sunset Wilds",
	60:  "Wii Koopa Cape",
	62:  "Tour Vancouver Velocity",
	112: "Tour Rome Avanti",
	114: "GCN DK Mountain",
	116: "Wii Daisy Circuit",
	118: "Tour Piranha Plant Cove",
	120: "Tour Madrid Drive",
	122: "3DS Rosalina's Ice World",
	124: "SNES Bowser's Castle 3",
	126: "Wii Rainbow Road",
	128: "Tour Paris Promenade",
	130: "3DS Toad Circuit",
	132: "N64 Choco Mountain",
	134: "Wii Coconut Mall",
	136: "Tour Tokyo Blur",
	138: "DS Shroom Ridge",
	140: "GBA Sky Garden",
	142: "Tour Ninja Hideaway",
	144: "Tour New York Minute",
	146: "SNES Mario Circuit 3",
	148: "N64 Kalimari Desert",
	150: "DS Waluigi Pinball",
	152: "Tour Sydney Sprint",
	154: "GBA Snow Land",
	156: "Wii Mushroom Gorge",
	158: "Tour Sky-High Sundae",
	160: "Tour London Loop",
	162: "GBA Boo Lake",
	164: "3DS Rock Rock Mountain",
	166: "Wii Maple Treeway",
	168: "Tour Berlin Byways",
	170: "DS Peach Gardens",
	172: "Tour Merry Mountain",
	174: "3DS Rainbow Road",
	176: "Tour Amsterdam Drift",
	178: "GBA Riverside Park",
	180: "Wii DK Summit",
	182: "Tour Yoshi's Island",
	184: "Tour Bangkok Rush",
	186: "DS Mario Circuit",
	188: "GCN Waluigi Stadium",
	190: "Tour Singapore Speedway",
}

// MK7 internal track IDs. Confirm the ranking category with a console submission.
var mk7Tracks = []string{
	"Mario Circuit", "Rock Rock Mountain", "Cheep Cheep Lagoon", "Daisy Hills",
	"Toad Circuit", "Shy Guy Bazaar", "Neo Bowser City", "DK Jungle",
	"Wuhu Loop", "Maka Wuhu", "Rosalina's Ice World", "Bowser's Castle",
	"Piranha Plant Slide", "Rainbow Road", "Wario Shipyard", "Music Park",
	"Wii Coconut Mall", "Wii Koopa Cape", "Wii Maple Treeway", "Wii Mushroom Gorge",
	"DS Luigi's Mansion", "DS Airship Fortress", "DS DK Pass", "DS Waluigi Pinball",
	"GCN Dino Dino Jungle", "GCN Daisy Cruiser", "N64 Luigi Raceway", "N64 Kalimari Desert",
	"N64 Koopa Troopa Beach", "GBA Bowser Castle 1", "SNES Mario Circuit 2", "SNES Rainbow Road",
}

func deluxeTrack(id int) (int, string) {
	switch {
	case id >= 0 && id < 48:
		return id, "150cc"
	case id >= 64 && id < 112:
		return id - 64, "200cc"
	case id >= 0 && id < 192:
		if id%2 == 0 {
			return id, "150cc"
		}
		return id - 1, "200cc"
	}
	return id, ""
}
func (g *Game) trackID(id int) int {
	if g.Slug == "mk8d" {
		id, _ = deluxeTrack(id)
	}
	return id
}

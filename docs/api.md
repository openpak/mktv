# Read APIs

OpenKart reads one JSON API per game. All are read-only, on the container network, never published; a game with no address configured is not offered. Every list is `{total, offset, limit, items}`; `limit` defaults to 20 and is capped at 100 (the course and player-ranking lists may also be a bare array or `{items}`; the site accepts both). PIDs are strings. Errors are `{"error": "..."}` with 400 (bad parameter), 404, 503 (store down; no detail leaked), 501 (feature unavailable).

| Game | Env on mktv | Server | Paths | Auth |
| --- | --- | --- | --- | --- |
| Mario Kart 8 (Wii U) | `MKTV_API_URL` | `mario-kart-8` (nex), `MK8_API_ADDR`, production `:22853` | `/api/v1/...` | none |
| Mario Kart 8 Deluxe (Switch) | `MKTV_MK8D_API_URL` | switch-nex, `MK8D_API_ADDR`, `:22854` | `/api/v1/...` | none |
| Mario Kart 7 (3DS) | `MKTV_MK7_API_URL` | `mario-kart-7` (nex), `MK7_API_ADDR`, `:22855` | `/api/v1/...` | none |
| Mario Kart Wii | `MKTV_MKW_API_URL`, `MKTV_MKW_API_KEY` | wfc-race, guarded HTTP `:20208` | `/api/mkw/v1/...` | header `X-WFC-Internal-Key` |

## What the site needs from each API

Paths below are relative to the game's prefix (`/api/v1` or `/api/mkw/v1`).

| Endpoint | Used for | Needed by |
| --- | --- | --- |
| `GET /courses` | `[{course, ranked, ghosts}]`: course lists, game home counts, the ghost list | all |
| `GET /courses/{n}/rankings?limit&offset` | `{rank, player, time_ms, time, updated, name?, ghost?}`, fastest first. `name` is shown instead of "Player <id>" when set (Mario Kart Wii: the Mii name); `ghost` is an optional object id linked inline when any row on the page carries one. Mario Kart Wii also accepts `?region=0..7` (0 Worldwide, 1 Japan, 2 United States, 3 Europe, 4 Australia, 5 Taiwan, 6 Korea, 7 China); non-worldwide queries go directly to the game API | all |
| `GET /courses/{n}/ghosts?owner&limit&offset` | ghost objects for a course (list and course page) | all |
| `GET /objects/{id}/body` | the ghost's bytes (thumbnails for highlights); the site always serves non-images as an attachment | all |
| `GET /players/{pid}/rankings` | `{course, rank, of, time}` per course, for "Your results" and the standing on a course page. `pid` is the Wii U PID (Mario Kart 8), the 3DS PID (7; the Wii U PID unless the account has its own), the decimal Switch id (8 Deluxe) or the Wii console user id (Wii) | all |
| `GET /players/{pid}/tournaments?limit&offset` | optional `{id, name, official?, season, rank, score, team?, updated}` standings shown in the "Tournament standings" table on `/me` (non-fatal if absent or unavailable) | Mario Kart 8, 8 Deluxe |
| `GET /tournaments?limit&offset`, `GET /tournaments/{id}?season=&limit&offset&player=` | tournaments (Mario Kart 7: communities; optional `?official=true` for Weekend Cups and tournament list filtering on Mario Kart 8 and 8 Deluxe) and one season's leaderboard (default `limit=100`, with optional `total_scores` for pagination). When signed in on Mario Kart 8 or 8 Deluxe, `mktv` passes `?player=<pid>` and renders an optional `my_score` (`Score`) banner above the leaderboard when the player is not on the current page. Extended fields: `official`, `owner_name`, `current_season`, `total_scores`, `repeat_type`, `gameset_num`, `icon_type`, `battle_time`, `red_team`, `blue_team`, `start_daytime`, `start_time`, `end_daytime`, `end_time`, `attributes` (verified MK8 and MK8D rule badges), `team_scores` (and optional `name` on each score row) | Mario Kart 8, 8 Deluxe, 7 |
| `GET /tournaments?limit&offset`, `GET /tournaments/{id}` | Mario Kart Wii competitions (`{id, ranked, best_ms, best, updated, rankings?}` where `id` is `32`–`32767` and `rankings` contains the top 100 `Rank` rows) for `/mkw/tournaments` and `/mkw/tournaments/{id}` | Mario Kart Wii |
| `GET /mktv?owner=`, `GET /objects/{id}` | Mario Kart TV highlights and one object | Mario Kart 8 only |

An object is `{id, owner, owner_name?, name, size, data_type, slot, tags, meta_size, meta_hex, thumbnail, rating, youtube_id, created, updated}` plus optional ghost fields `{course, time_ms, time, name}` and Mario Kart Wii ghost metadata `{character_name, vehicle_name, controller_name, drift_type, laps_ms}`; the site uses `id`, `owner`, `name`, `size`, `time`, `updated` (plus the driver/vehicle/drift/controller summary and formatted lap splits on Mario Kart Wii) for ghosts.

## Mario Kart 8: what is a fact and what is inferred

Facts (NintendoClients by Kinnay, MIT: `ranking_mk8d.py`, `matchmaking_mk8d.py`): rankings are the Ranking protocol with the category as the course and ascending scores; time-trial scores are milliseconds; tournaments are `SimpleSearchObject` rows with competition leaderboards (higher score first).

Inferred, because no retail console has uploaded to this server yet (the production DataStore holds no objects): a ghost is a DataStore object with a persistence slot (key scheme `ghosts/<pid>/<slot>.bin`) whose `data_type` is the course; a highlight is a public finished object with no persistence slot that refers to no other object (`MK8_MKTV_DATA_TYPE` narrows it to one `data_type` once it is known); a thumbnail is an object whose `refer_data_id` is the highlight. Every object carries its raw `data_type`, `tags` and metadata size so the site can be corrected without a server change.

`youtube_id` on an object is reserved for the highlight upload feature and is empty until it exists; the site embeds it only when it is an 11-character id.

## Other games

Course ids per game, FACTS versus inferred:

- **Mario Kart Wii**: `course` is wfc-common's leaderboard course id, 0 to 31 (`platforms/wii-ds/infra/wfc-common/common/mario_kart_wii.go`, 0x00 Mario Circuit to 0x1F GBA Shy Guy Beach). Fact; named on the site. `player` is a profile ID. Use `/users/{userid}/rankings` with `wfc_user_id` to resolve the linked profiles. Competitions use course ids `32`–`32767` via `GET /api/mkw/v1/tournaments` and `GET /api/mkw/v1/tournaments/{id}` (they are excluded from `/cups`).
- **Mario Kart 8 Deluxe**: `course` is the Ranking category; all 96 tracks are mapped from the NintendoClients table, with separate 150cc and 200cc boards per track (192 boards total, plus `65535` for unassigned legacy ghosts). `player` is the Switch principal id as a decimal string (the 16-hex network service account id read as a number), which is `switch_pid`.
- **Mario Kart 7**: `course` is the number the game uses as the ranking category (NintendoClients: Ranking and DataStore protocols); the mapping to a course is not confirmed. Communities (NintendoClients: Mario Kart 7 communities) fill the tournaments endpoints.

### Deluxe rolling upgrades

Current servers classify replays by track and engine class. Older servers may report every ghost on board zero until their last game session ends. OpenKart can regroup that legacy list using the persistence slot, which matched each decoded board in the verified uploads. It keeps genuine Mario Circuit records at zero and labels missing or invalid slots as unassigned. A mixed or incomplete snapshot is left alone.

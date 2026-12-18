# Changelog — OpenKart (mktv)

## Unreleased

- **MK8 (Wii U) rule badges & layout polish**: Render verified Mario Kart 8 (Wii U) tournament rule badges (`150cc Grand Prix`, `No Teams`/`Team Game`, `All Vehicles`) from `attributes[1]`, `attributes[4]`, and `attributes[5]`, and add vertical spacing around `.table-wrap` and section `<h3>` headings on `/me`.
- **Mario Kart Wii competitions**: Enable Competitions (`TournamentsLabel: "Competitions"`) for Mario Kart Wii on `/mkw`, `/mkw/tournaments`, and `/mkw/tournaments/{id}` (excluding `mkw` from `/cups` and validating competition IDs `32`–`32767`), with `/readyz` decoding `/tournaments?limit=1` as `Page[json.RawMessage]`.
- **Player tournament standings**: Pass `?player=<pid>` to `/tournaments/{id}` when signed in on MK8/MK8D and show a highlighted `Your standing` banner when `my_score` is returned for a player not on the current leaderboard page; query optional `GET /players/{pid}/tournaments?limit=50` on `/me` to render a `Tournament standings` table (ignoring unavailable/non-fatal errors).
- **Local time, `og:image`, MKW ghost details & `/cups` pagination**:
  - Mark absolute `timeHTML` elements with `data-abs` and add deferred `static/localtime.js` to format them in the visitor's local timezone via `Intl.DateTimeFormat` (keeping UTC in `title` and as the no-JS fallback, leaving relative `agoHTML` labels untouched).
  - Emit `<meta property="og:image" content="{{.PublicURL}}/static/apple-touch-icon.png?v={{.Asset}}">` when `PublicURL` is configured.
  - Append `ControllerName` to `Object.Combo()` and add `Object.LapsLabel()` (`m:ss.mmm / ...`), rendered on MKW ghost rows.
  - Paginate `/cups` upstream fetches in pages of 100 (up to 5 pages / 500 cups per game).

- **Tournament pagination & rule badges**: Paginate tournament leaderboards in pages of 100 using `limit`/`offset` and `total_scores` (preserving `?season=` in pager links), and render verified MK8D rule badges (`150cc Grand Prix`, `No Teams`/`Team Game`, `All Vehicles`) when present.
- **Inline ranking ghost links**: Show a `Ghost` download column on course ranking tables whenever at least one row on the page carries a `ghost` object ID.
- **Mario Kart Wii metadata & regional rankings**: Decode optional MKW ghost fields (`character_name`, `vehicle_name`, `controller_name`, `drift_type`, `laps_ms`), display the compact driver/vehicle/drift combo on MKW ghost rows, and add a region filter bar (`Worldwide` plus regions `1`–`7`) on MKW course pages (querying the game API directly and preserving `region` in pager links).
- **Filters, semantic time, `POST /auth/logout` & cache hygiene**:
  - Add `All` / `150cc` / `200cc` filters on MK8D game home and ghosts pages (`?cc=150`/`?cc=200`), and `All` / `Official only` filter links on MK8/MK8D tournament lists (`?official=true`).
  - Wrap rendered timestamps in semantic `<time datetime="...">` elements (keeping UTC text as default, no inline scripts).
  - Switch `/auth/logout` from `GET` to `POST` with an inline nav form.
  - Evict expired entries before clearing the full API response cache above 512 entries, and coalesce concurrent identical cache-miss GETs while honoring waiter context cancellation.
- **Public rankings fallback & readiness**: Fall back to the game's own rankings API when the public rankings API returns an empty HTTP 200 (keeping the empty 200 if the game API fails), log the failing game and step on `/readyz`, and check the game's rankings endpoint before failing `/readyz` on an empty public ranking.
- **Ghost & media handling**: Return HTTP 200 with the unavailable empty state on `/ghosts` when the upstream reports unsupported; preserve sanitized attachment filenames (such as `.rkg`) from upstream `Content-Disposition` headers and cache ghost downloads for one hour.
- **Tournaments & Weekend Cups**:
  - Sort upcoming cups soonest-first on `/cups`, remove MK7 from `/cups` queries and lede, format 12-digit community codes as `XXXX-XXXX-XXXX`, fix `RepeatLabel`/`GamesetLabel` mappings for MK8D, and drop the raw `battle_time` suffix.
  - Show `Official` badges, status pills and formatted codes on game home tournament rows, and sort official cups (Live, Upcoming soonest-first, Ended newest-first) ahead of community tournaments on game home and tournament lists.
  - Support optional `owner_name`, `current_season`, and per-score `name` fields (with `next` season navigation when `current_season > season`), optional `owner_name` on highlight objects, and numbered fallback titles for unnamed tournaments (`Tournament N` / `Community N`).
- **UI, CSP & SEO**: Move the footer blurb inline style into `mktv.css`, use a responsive `auto-fit` grid for `.stats`, rename pager links to `Previous`/`Next`, add canonical/OpenGraph/Twitter card tags and per-page descriptions, preserve query strings in `/auth/login?next=`, show MKW profile IDs on `/me` when present, and update `/about` copy.
- **CI & docs**: Build and publish `:latest` and `:sha-<short>` on pushes to `main` (with `go test -race`), remove the broken `docs/provenance.md` link, and update `docs/api.md`, `docs/deploy.md`, and course-table comments.

## v0.7.2 — 2026-12-14

- Handle termination during service restarts. Allow active requests up to six seconds to finish. Long-lived connections can close at the deadline.

## v0.7.1 — 2026-12-14

- **Team ID label fix**: Fixed `Tournament.TeamLabel` so team ID `0` renders `RedLabel` and team ID `1` renders `BlueLabel`, matching Mario Kart 8 and Mario Kart 8 Deluxe team score records.

## v0.7.0 — 2026-12-14

- **Weekend Cups hub & extended tournament views**:
  - Extended `Tournament` DTO backward-compatibly with `official`, `repeat_type`, `gameset_num`, `icon_type`, `battle_time`, `red_team`, `blue_team`, `start_daytime`/`start_time`/`end_daytime`/`end_time`, `attributes`, and `team_scores`.
  - Added `/cups` Weekend Cups hub page (linked in top nav and footer) aggregating official cups across Mario Kart 8, Mario Kart 8 Deluxe, and Mario Kart 7 with status pills (`Upcoming`, `Live`, `Ended`) and team totals.
  - Enhanced `/tournaments` and `/tournaments/{id}` templates with official badges, status pills, recurrence/ruleset facts, Red vs Blue team score breakdowns, per-row team names, and season navigation links.

## v0.3.4 — 2026-11-04

- Tests no longer reach the live openpak.org rankings API (v0.3.3's release build failed on it); the phone dropdown from v0.3.3 ships in this release.

## v0.3.3 — 2026-11-04

- Phones: the game sub-navigation (Overview, Courses, Ghosts, Tournaments) becomes one native dropdown when it does not fit on a line. Pills stay on desktop and without JavaScript. New `static/pillselect.js`.

## v0.3.2 — 2026-11-03

- Deploy docs: production now serves all four games. Mario Kart 8 Deluxe runs on the host network, so mktv reaches it as `http://host.containers.internal:22854`; Mario Kart 7 needs `MK7_API_ADDR=:22855` set on its server; `MKTV_MKW_API_KEY` is wfc-race's `WFC_INTERNAL_KEY`.

## v0.3.1 — 2026-11-02

- Course rankings come from the openpak.org public rankings API (`/api/v1/rankings/{game}/{course}`), so
  OpenKart shows the same numbers and player names as openpak.org and the app. The game's own read API
  answers only if openpak.org does not. "You" highlighting also matches the OpenPak account id.

## v0.3.0 — 2026-11-01

- Four games: Mario Kart 8 (Wii U), Mario Kart 8 Deluxe (Switch), Mario Kart 7 (3DS) and Mario Kart Wii. A game switcher in the top bar (Wii U, Switch, 3DS, Wii), a section bar per game, game cards on the home page and a home page per game with counts. Mario Kart 8 keeps `/highlights`, `/courses`, `/tournaments`, `/me`; the others live under `/mk8d/`, `/mk7/`, `/mkw/`
- A game with no API address is not offered; a game whose server does not answer shows a friendly "not answering right now" page, and the other games stay up
- New Ghosts section (`/ghosts`, `/{game}/ghosts`) with a download button; ghost files are always served as an attachment
- Tournaments for Mario Kart 8, 8 Deluxe and 7 (communities there); none for Wii
- "Your results" covers every game: Wii U PID (Mario Kart 8), 3DS PID (Mario Kart 7; `n3ds_pid` if present, else the Wii U PID, which is the same PNID), Switch id (8 Deluxe), Wii console user id (Mario Kart Wii). A game with no linked console says so, with a link to openpak.org
- The session cookie carries `wiiu_pid`, `n3ds_pid`, `switch_pid`, `wfc_user_id` (all optional, strings or numbers) and stays under 400 bytes
- Course names: Mario Kart Wii is named (wfc-common order); the other games stay "Course N" until the ranking category mapping is confirmed on a console (docs/gaps.md)
- Mario Kart Wii: `/api/mkw/v1/...` with the internal key header
- New env: `MKTV_MK8D_API_URL`, `MKTV_MK7_API_URL`, `MKTV_MKW_API_URL`, `MKTV_MKW_API_KEY`, `MKTV_<GAME>_COURSES_FILE`. `MKTV_API_URL` (Mario Kart 8) is now optional; at least one game is needed
- Description, about page and footer text name the four games
- Friendly 404 page for unknown addresses
- Body text is sans-serif again: base.css now defines `--font-sans` as openpak.org does; `scripts/sync-css.sh` copies it from the source, and a test checks it

## v0.2.3 — 2026-11-01

- Sign out ends only this site's session and returns to the home page; it no longer goes through openpak.org's "Sign out of OpenPak?" page, and openpak.org stays signed in. The next Sign in may sign straight back in while openpak.org is signed in

## v0.2.2 — 2026-11-01

- Footer line "Part of the OpenPak network" moved to the bottom line, as on the other Open sites

## v0.2.1 — 2026-11-01

- The site's only address is kart.openpak.org (was openkart.openpak.org): default public URL, sign-in redirect and docs
- Footer: "Part of the OpenPak network", linking to openpak.org

## v0.2.0 — 2026-11-01

- Sign-in through openpak.org single sign-on (`/auth/login`, `/auth/callback`, `/auth/logout`; state and PKCE, server-side code exchange). The top bar has the same Sign in button and account chip as openpak.org; the site has no sign-in form
- "Your results" (`/me`) is back, keyed by the Wii U player ID the account carries; an account with no Wii U linked is told so, with a link to openpak.org
- New: `SSO_CLIENT_OPENKART_SECRET`. `MKTV_CORE_URL` is now openpak.org's website, server to server

## v0.1.3 — 2026-11-01

- Removed the site's own sign-in form, the "Your results" page and sign-out. Sign-in comes back through openpak.org's single sign-on, not a separate form

## v0.1.2 — 2026-11-01

- Top bar and footer show only the OpenKart mark and name; OpenKart favicon and touch icon
- Footer follows the shared Open-site layout (OpenPak, OpenKart, Project, Legal)

## v0.1.1 — 2026-11-01

- Default port 20190 (20150 belongs to connectivity)

## v0.1.0 — 2026-11-01

- First release: highlights, courses (ranking and ghosts), tournaments, About
- Sign-in through OpenPak core accounts (password and two-factor); `/me` shows your times and highlights
- openpak.org's header, footer and stylesheet (`scripts/sync-css.sh`), light and dark, M PLUS Rounded 1c self-hosted
- YouTube embed slot per highlight, drawn only when the API reports a video id
- Tag-only `release.yml` publishing `ghcr.io/openpak/mktv`

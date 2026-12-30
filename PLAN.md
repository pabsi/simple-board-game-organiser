# Simple Board Game Organiser — Plan

A self-hosted web app for a group of players to keep a catalogue of board games, log play sessions, and rate games they have played.

## 1. Scope

### In scope (v1)

- One-time **setup wizard** to add the first players. The UI calls members "players"; the code and API keep the name `members`.
- **Members**: add, rename, archive; delete only if archived and with no history (sessions, ratings or owned games), so history is preserved.
- **Games catalogue**: create, edit, archive; delete only if the game has no sessions.
- **Play sessions**: date, duration, participating members, notes.
- **Ratings**: 1–5 stars, one per member per game, updatable, allowed only after that member has played that game.
- **Stats**: most played, total playtime, average rating per game, least recently played.
- **UI in English and Spanish**, switchable at runtime.
- **Docker-first** deployment, single container, local builds.

### Out of scope (v1, may come later)

- Authentication / user management.
- Scores and teams. (Winners were added later: R12.)
- Guests (non-member players).
- Live session timer.
- Cover images, BGG API import.
- Rating comments.
- CSV/JSON export.
- CI and publishing images to ghcr.io.
- Frontend automated tests.

## 2. Tech stack

| Layer | Choice | Reference |
|---|---|---|
| Language (backend) | Go 1.26 (required by modernc.org/sqlite and goose) | https://go.dev/doc/devel/release |
| HTTP routing | stdlib `net/http` (method + wildcard patterns, Go ≥ 1.22) | https://go.dev/blog/routing-enhancements |
| SQLite driver | `modernc.org/sqlite` (pure Go, no CGO) | https://pkg.go.dev/modernc.org/sqlite |
| Query layer | `sqlc` (SQL → type-safe Go) | https://docs.sqlc.dev/ |
| Migrations | `goose`, migrations embedded in the binary | https://github.com/pressly/goose |
| Frontend | Vue 3 + Vite + TypeScript + Vue Router | https://vuejs.org, https://vite.dev |
| i18n | `vue-i18n` | https://vue-i18n.intlify.dev |
| Styling | Pico CSS | https://picocss.com |
| Packaging | Frontend build embedded with Go `embed` → single binary | https://pkg.go.dev/embed |
| Runtime | Docker (linux/amd64), Docker Compose | https://docs.docker.com/compose/ |

## 3. Architecture

```
Browser (Vue SPA)
   │  JSON over HTTP (/api/*)
   ▼
Go binary ── serves embedded SPA (/) + REST API (/api/*) + /healthz
   │  database/sql (modernc.org/sqlite)
   ▼
SQLite file on Docker volume (/data/app.db)
```

- Administration (players and settings) and every write (creating, editing, deleting and rating games and sessions) need the admin login; reading is open. The app is intended for a trusted home network only; it must not be exposed to the internet.
- SQLite connection pragmas on every connection:
  - `foreign_keys = ON`: off by default in SQLite (https://www.sqlite.org/foreignkeys.html §2).
  - `journal_mode = WAL` (https://www.sqlite.org/wal.html).
  - `busy_timeout = 5000`.
- Unknown non-`/api` paths fall back to `index.html` so Vue Router history mode works.

## 4. Data model

```sql
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);  -- e.g. ('setup_completed', 'true')

CREATE TABLE members (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE COLLATE NOCASE,
  color       TEXT,                       -- hex, used as avatar colour
  created_at  TEXT NOT NULL,              -- UTC, RFC 3339
  archived_at TEXT,                       -- NULL = active
  family_member INTEGER NOT NULL DEFAULT 0 -- 0/1; family is listed first in Administration
);

CREATE TABLE games (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE COLLATE NOCASE,
  labels      TEXT COLLATE NOCASE,        -- comma-separated, e.g. 'Deck building, Co-op'; autocompleted
  min_players INTEGER CHECK (min_players >= 1),
  max_players INTEGER CHECK (max_players >= min_players),
  est_minutes INTEGER CHECK (est_minutes > 0),
  link        TEXT,                       -- the game's page on any website (BGG, Zacatrus, …); was bgg_link
  online_game_url TEXT,                   -- where it is played online, usually its Board Game Arena page
  image       TEXT,                       -- picture URL (https, remote; usually the BGG cover)
  image_file  TEXT,                       -- its downloaded copy in the images folder: "<sha256>.jpg|png"; NULL = shown from image
  notes       TEXT,
  owned_by    INTEGER REFERENCES members (id),  -- NULL = yours; Random game! and Clean the dust! offer only yours
  archived_at TEXT
);

CREATE TABLE sessions (
  id               INTEGER PRIMARY KEY,
  game_id          INTEGER NOT NULL REFERENCES games(id) ON DELETE RESTRICT,
  played_on        TEXT NOT NULL,         -- calendar date 'YYYY-MM-DD' (no timezone)
  duration_minutes INTEGER NOT NULL CHECK (duration_minutes > 0),
  notes            TEXT,
  created_at       TEXT NOT NULL
);

CREATE TABLE session_players (
  session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  member_id  INTEGER NOT NULL REFERENCES members(id) ON DELETE RESTRICT,
  won        INTEGER NOT NULL DEFAULT 0 CHECK (won IN (0, 1)),  -- R12, migration 00003
  PRIMARY KEY (session_id, member_id)
);

CREATE TABLE ratings (
  member_id  INTEGER NOT NULL REFERENCES members(id) ON DELETE RESTRICT,
  game_id    INTEGER NOT NULL REFERENCES games(id)   ON DELETE RESTRICT,
  stars      INTEGER NOT NULL CHECK (stars BETWEEN 1 AND 5),
  updated_at TEXT NOT NULL,
  PRIMARY KEY (member_id, game_id)
);
```

Indexes: `sessions(game_id, played_on)`, `session_players(member_id)`.

## 5. Business rules

| ID | Rule | Enforced in |
|---|---|---|
| R1 | Setup is complete when `settings.setup_completed = 'true'`. It requires ≥ 1 member. Until then every UI route redirects to `/setup` and non-setup API writes return `409 setup_required`. | API + router guard |
| R2 | Members are archived, not deleted. Only an archived member with no sessions, ratings or owned games can be deleted (`409 member_not_archived` / `409 member_has_history`; the `ON DELETE RESTRICT` foreign keys are the check). Archived members cannot be added to new sessions. Their existing sessions and ratings stay and count in stats. The last active member cannot be archived (`409 last_active_member`). | API |
| R3 | A game with sessions cannot be deleted (`409 game_has_sessions`); it can be archived. Archived games are hidden from "new session" pickers. | FK `RESTRICT` + API |
| R4 | A session has ≥ 1 player, all active members, and an active game. When an existing session is edited, archived members already in it and its game (even if since archived) may stay. `played_on` is a valid date; a future one schedules the session (R13). Duration is 1–1440 minutes. | API |
| R5 | A member may rate a game only if they appear in ≥ 1 session of that game (`409 rating_requires_play`). A SQLite `CHECK` cannot contain a subquery (https://www.sqlite.org/lang_createtable.html), so this rule is checked in the API, with a `BEFORE INSERT`/`BEFORE UPDATE` trigger on `ratings` as backstop. | API + trigger |
| R6 | One rating per (member, game); rating again overwrites (upsert). | PK |
| R7 | If deleting a session removes a member's only play of a game, their existing rating is kept and still counts. It is read-only until they play the game again, and it can still be removed. | API + DB |
| R8 | `labels` is an optional list of free-text labels, at most 10 per game and 40 characters each. Labels are trimmed, a comma inside one splits it in two, and case-insensitive duplicates are dropped. Suggestions come from existing distinct labels (case-insensitive substring match). When a label matches an existing one case-insensitively, the existing spelling on another game is reused, so `deck building` does not create a duplicate of `Deck building`. A game can still change the case of a label that no other game uses. | API |
| R9 | `link`, `online_game_url` and `image` are optional. If present each must be an `https` URL with a host and no credentials, at most 500 characters. | API |
| R10 | `min_players ≤ max_players`, positive durations, stars 1–5. | CHECK + API |
| R11 | Timestamps are stored in UTC (RFC 3339) and shown in browser local time. `played_on` is a plain date. | API + UI |
| R12 | A session has zero or more winners, all of them players of that session (`winner_ids ⊆ member_ids`, else `winner_ids: not_player`). None means co-op, a tie or not recorded; several means a shared win. The scoreboard ranks members by wins, then win rate, then name. Plays count only sessions with at least one winner, so sessions without a result do not lower anyone's win rate. Equal wins and win rate share a rank. | API + UI |
| R13 | A session dated after today is scheduled: it is listed on the Sessions page with a notice and an .ics export, and counts nowhere else (stats, plays, last played, ratings, scoreboard, home and game pages) until its day comes. "Today" is the server's UTC date in the API and the browser's local date in the UI. It has no winners (`winner_ids: scheduled`; one day of slack for time zones). | API + UI |

## 6. REST API

All JSON, with snake_case field names. Errors: `{"error": {"code": "rating_requires_play", "message": "..."}}`. The `code` is stable and the frontend translates it. Validation errors are `400 validation_failed` with `fields`, a map from field to code (`required`, `too_long`, `duplicate`, `invalid`). For example, `{"members.0.name": "required"}`.

(admin) endpoints need the admin session cookie: `401 admin_login_required` without it, `403 admin_password_not_set` while no password exists.

| Method | Path | Purpose |
|---|---|---|
| GET | `/healthz` | Liveness/readiness (DB ping) |
| GET | `/api/setup/status` | `{ "completed": bool, "admin_password_from_env": bool }` |
| POST | `/api/setup` | Create initial members, store the admin password (`admin_password`, required unless `ADMIN_PASSWORD` is set) and mark setup complete |
| GET | `/api/admin/status` | `{ "password_set": bool, "from_env": bool, "logged_in": bool }` |
| POST | `/api/admin/login` | `{ "password" }`: sets the `admin_session` cookie (HttpOnly, SameSite=Strict, 24 h). `401 wrong_password`, `403 admin_password_not_set` |
| PUT | `/api/admin/password` | `{ "current_password", "new_password" }`. The first password needs nothing else; after that, a session and the current password. Ends every other session. `409 password_from_env` when `ADMIN_PASSWORD` is set |
| GET | `/api/admin/backup` (admin) | `.tar.gz` download: `database.sqlite` (a `VACUUM INTO` copy) and `images/<sha256>.jpg|png`. |
| POST | `/api/admin/restore` (admin) | Body: a file from `/api/admin/backup` (at most 100 MB, packed and unpacked). Every entry is checked (only those names; pictures must match their hash and type; database must pass `quick_check` and not be newer than the app's migrations) before the database is replaced with SQLite's backup API and migrated, and the pictures replaced. `204`; `422 invalid_backup`, `422 backup_too_new`. |
| GET / PUT | `/api/admin/settings` (admin) | `{ "bgg_enabled": bool, "bgg_api_key": string, "flaresolverr_url": string, "zacatrus_fetch_metadata": bool, "bga_fetch_metadata": bool, "download_images": bool }` (BoardGameGeek API, off by default). PUT replaces all; the key is trimmed, at most 200 characters, and kept when BGG is disabled. `flaresolverr_url` is empty or an http(s) URL; when set it overrides `FLARESOLVERR_URL`. |
| GET | `/api/members?archived=` | List members by name: all by default, `true` for archived only, `false` for active only |
| POST | `/api/members` (admin) | Add member (`name`, `color`, `family_member`) |
| PATCH | `/api/members/{id}` (admin) | `name`, `color` (`null` clears it), `archived` and `family_member` (true/false); fields left out are unchanged |
| DELETE | `/api/members/{id}` (admin) | Delete an archived member with no history (R2) |
| GET | `/api/games?archived=&label=&q=&sort=&order=` | List/filter games. `label` can be repeated; games must have all the given labels. `archived`: active only by default, `true` for archived only, `all` for both. `sort`: `name` (default, Unicode collation), `duration`, `avg_duration` (`avg_minutes`), `players` (max), `plays`, `last_played` or `rating` (average). `order`: `asc` (default) or `desc`. Unset values sort last; ties are broken by name. Each game includes `session_count`, `last_played_on`, `avg_minutes` (average session duration, rounded; null if never played, archived games included), `avg_rating` and `rating_count`. |
| POST | `/api/games` | Create game. With the BGG API enabled and a key set, a new game with a BGG game, expansion or accessory link and no `image` gets its picture from the API, as `fetch-image` does; if that fails (10 s limit) the game is still created, without a picture. |
| GET | `/api/games/{id}` | Game detail (+ ratings, session summary). In every game (and `game_image`/top game), `image` is the picture to show: `/images/<file>` when downloaded, else the external URL, which is always in `image_source` (what the form edits; requests still send it as `image`). |
| PATCH | `/api/games/{id}` | Edit / archive. POST and PATCH download a new `image` while the `download_images` admin switch is on (default on); if that fails the game is still saved, shown from the external URL, with `image_download_failed: true` in the response. |
| POST | `/api/games/{id}/download-image` (admin) | Download the game's external picture and serve it from here. `409 image_download_disabled`, `409 game_has_no_image`, `502 image_download_failed`. Returns `{ "image": url }`. |
| GET | `/images/{name}` | A downloaded picture: only `<sha256>.jpg` or `.png` names, else 404. `Cache-Control: public, max-age=31536000, immutable`, an `ETag`, `X-Content-Type-Options: nosniff` and `Content-Security-Policy: default-src 'none'; sandbox`. Downloads go only to public internet addresses (checked on every connection and redirect, https only), at most 10 MB and 25 megapixels; JPEG, PNG, GIF and WebP are recognised by content, shrunk to 512 px on the longer side and re-encoded (JPEG, or PNG when transparent). Files no game uses are deleted; turning `download_images` off deletes them all. |
| POST | `/api/games/{id}/fetch-image` (admin) | Set the game's `image` from its `link` or `online_game_url` page. Supported sites: BoardGameGeek, Zacatrus and Board Game Arena (any `*.boardgamearena.com` game panel; no Cloudflare, so no FlareSolverr) (`422 unsupported_site` when neither is; nothing is fetched). A BGG URL in either field wins and is the only one tried. Otherwise the supported URLs are tried in order (`link`, then `online_game_url`) until one gives a picture, each only while its site's "Fetch metadata if possible" admin switch is on (default on); `422 fetch_disabled` when every supported one is off. The page is requested directly; if Cloudflare answers with a challenge (`cf-mitigated: challenge`), it is read through FlareSolverr (admin setting, else `FLARESOLVERR_URL`), or `503 image_fetch_unavailable` without either. With the BGG API enabled and a key set (admin settings), pictures of BGG game, expansion and accessory pages come instead from the XML API2 (`GET https://boardgamegeek.com/xmlapi2/thing?id=…`, `Authorization: Bearer <key>`, its `<image>`); other BGG pages (e.g. versions) are still scraped. The picture URL must pass the same checks as `image` (R9), else `502 image_fetch_failed`. It is only saved if the game's links did not change meanwhile, else `409 game_changed`. Also `409 game_has_no_link`. The picture is then downloaded as on PATCH (a failed download keeps the external URL). Returns `{ "image": url }`, the picture to show. |
| DELETE | `/api/games/{id}` | Delete if no sessions (R3; otherwise `409 game_has_sessions`). Leftover ratings (R7) are deleted with the game. |
| GET | `/api/game-labels?q=` | Distinct labels for autocomplete |
| GET | `/api/sessions?game_id=&member_id=&from=&to=` | List sessions, newest first, each with `game_name` and `players`. `from` and `to` are inclusive dates. |
| POST | `/api/sessions` | Log a session: `game_id`, `played_on`, `duration_minutes`, `notes`, `member_ids` (duplicates are ignored), `winner_ids` (optional, subset of `member_ids`; R12). On PATCH, removing a player also removes them as a winner. |
| GET / PATCH / DELETE | `/api/sessions/{id}` | Read / edit / delete a session. With PATCH, fields left out are unchanged and `member_ids` replaces the players. Deleting keeps ratings (R7). |
| GET | `/api/games/{id}/ratings` | `avg_rating`, `rating_count`, and `members`: everyone who played or rated the game, with `plays`, `stars` and `can_rate` (R5) |
| PUT | `/api/games/{id}/ratings/{memberId}` | Upsert rating with `{"stars": 1–5}` (R6). Returns `409 rating_requires_play` unless the member played the game (R5); archived members who played may rate. Returns the game's ratings. |
| DELETE | `/api/games/{id}/ratings/{memberId}` | Remove a rating (also allowed for ratings kept under R7). Returns the game's ratings. |
| GET | `/api/scoreboard` | Members who played a session with a winner: `wins`, `plays`, ranked (R12) |
| GET | `/api/stats` | Dashboard stats (section 1). Totals (sessions and minutes) include archived games. The game lists cover active games only, top 5 each: `most_played`, `least_recently_played` (never-played first). |

## 7. Frontend

### Pages

- `/setup`: wizard (add members → confirm).
- `/`: dashboard with stats overview and recent sessions.
- `/games`, `/games/new`, `/games/:id`, `/games/:id/edit`: catalogue with filters (labels as a checkbox dropdown, archived). The detail page shows "Website link" and, under it, "Play online" (`online_game_url`), then ratings and a star widget per member, enabled only for members who have played (R5).
- `/sessions`, `/sessions/new`, `/sessions/:id/edit`. The session form ticks winners from the session's players.
- `/scoreboards`: all-time winners (R12).
- `/admin`: administration (cog icon in the toolbar; `/settings` redirects there). Locked until an admin password is set (red banner with "Change now") and then behind a login. 🔑 changes the password (disabled when `ADMIN_PASSWORD` sets it), 💾 saves. "Players" (👤➕ adds one): active family members shown; "Other players" and "Archived players" in accordions. Row actions are icons: ✏️ rename, 📥 archive, 📤 restore, 🗑️ delete (archived players with no history), 👪➕/👪➖ in or out of the family. "Sources": accordions per website: "BoardGameGeek Settings" (a switch to use the BGG API and its API key, editable only while the switch is on; with both set, BGG pictures come from the API) and "Zacatrus Settings" and "Board Game Arena Settings" (a "Fetch metadata if possible" switch each, on by default; used only when the game has no BGG link). Outside them: the FlareSolverr URL and "Fetch games pictures", which fetches, one at a time, the picture of every active game with a link and no picture, with a progress bar pinned to the bottom of the page.

### Labels autocomplete

The game form has one comma-separated labels input. A combobox component debounces input and calls `/api/game-labels?q=` with the label being typed (after the last comma). It shows matching labels not entered yet and allows free text. Picking one appends it and a comma. Native `<datalist>` was considered, but its behaviour varies across browsers, mobile ones in particular, so a small custom component is preferred.

### Layout and responsiveness

- **Designed for desktop first** (16:9 widescreen): a sidebar navigation, and multi-column tables and grids.
- Responsive down to phones in **portrait and landscape**: the sidebar collapses to a top or hamburger menu, tables become cards, and touch targets are at least 44 px.
- Breakpoints follow Pico CSS defaults. Layouts are verified at 1920×1080, 1366×768, 844×390 and 390×844.

### i18n

- `vue-i18n` with `locales/{en,es,it,fr,de}.json`.
- Initial locale comes from `localStorage`, falling back to `navigator.language` and then `en`. It is switched from the language button at the top right of every page, which opens a dialog listing the languages with their flags. Next to them, a light/dark theme toggle starts from the system preference and remembers the choice (Pico CSS `data-theme`).
- Dates and numbers are formatted with `Intl` APIs for the active locale.
- User data (game names, labels, notes) is not translated. API error `code`s map to translated messages.

## 8. Docker

- **Multi-stage `Dockerfile`**:
  1. `node:24` stage: `npm ci && npm run build` produces `internal/web/dist`.
  2. `golang:1.26` stage: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build` with `internal/web/dist` embedded.
  3. Runtime: `gcr.io/distroless/static-debian12:nonroot`, containing the binary only. `/data` is pre-created and owned by the nonroot user.
  - An exec-form `HEALTHCHECK` that calls the binary itself (`/app healthcheck`), because distroless has no shell or curl.
- **`compose.yaml`**:
  - One service, `app`, with port `8080` and the named volume `bgdata:/data`.
  - `restart: unless-stopped`. The healthcheck is inherited from the image.
- **Configuration via env vars**:
  - `PORT` (default `8080`).
  - `DB_PATH` (default `/data/app.db`).
  - `LOG_LEVEL` (default `info`).
  - `ADMIN_PASSWORD` (optional): the Administration password. When set it wins over the one stored in the app, which then cannot be changed there.
  - `FLARESOLVERR_URL` (optional): FlareSolverr used to read pages behind a Cloudflare challenge (BGG) when fetching game pictures. The Administration page can override it.
- **Storage**: keep the volume on local disk. WAL mode does not work on network filesystems, and the `-wal`/`-shm` files must stay next to the DB (https://www.sqlite.org/wal.html).
- **Backup**: run `docker compose exec app /app backup /data/backup-YYYYMMDD.db`, which runs `VACUUM INTO` (https://www.sqlite.org/lang_vacuum.html). Do not copy the live DB file.
- **Migrations**: run automatically at startup.
- **Platform**: `linux/amd64` only. Building with `docker compose build` is local; ghcr.io may come later.

## 9. Repository layout

```
cmd/server/main.go          # entrypoint: serve | backup | healthcheck
internal/config/            # env parsing
internal/db/
  migrations/               # goose SQL migrations (embedded)
  queries/                  # sqlc input .sql
  sqlc/                     # sqlc generated code
internal/api/               # handlers, validation, error codes
internal/web/               # embed + SPA fallback handler
web/                        # Vite + Vue app
  src/locales/{en,es}.json
Dockerfile
compose.yaml
sqlc.yaml
Makefile                    # dev, generate, test, build, docker
PLAN.md
README.md
```

### Development workflow

- `make dev` copies the Docker app's database into `data/dev.db` (when the app is running), then runs the Go server on `:8081` and the Vite dev server on `:5173`, which proxies `/api` to `:8081`. Port 8081 lets it run next to the Docker app on `:8080`.
- `make generate` runs `sqlc generate`.
- `make test` runs `go test ./...` against an in-memory SQLite database.
- `make docker` runs `docker compose build && docker compose up -d`.

## 10. Testing

- Go handler tests with `net/http/httptest` against a fresh in-memory DB with migrations applied.
- Each business rule R1–R11 has at least one test.
- No frontend automated tests in v1; layouts and responsiveness are checked manually at the resolutions listed in section 7.

## 11. Milestones

| # | Milestone | Done when |
|---|---|---|
| M0 | Scaffolding: Go module, Vite + Vue + TS, Pico, vue-i18n, Makefile, Dockerfile, compose | `make docker` serves a placeholder page; `/healthz` returns 200 |
| M1 | Schema and migrations, sqlc setup, pragmas | Migrations apply on startup; tests run on in-memory DB |
| M2 | Setup wizard and members | R1, R2 tested; first run redirects to `/setup` |
| M3 | Games catalogue (type autocomplete, portable, co-op, BGG link) | R3, R8, R9, R10 tested; filters work |
| M4 | Sessions | R4, R7 tested; create, edit and delete sessions; games list sorts by times played and last played |
| M5 | Ratings | R5, R6 tested; star widget only for members who have played; games list sorts by average rating |
| M6 | Stats dashboard | All stats in section 1 shown |
| M7 | i18n completion, responsive polish, backup command | EN/ES complete; layouts verified at the section 7 resolutions; backup works |

## 12. Deferred / future ideas

- Scores and co-op win/loss results.
- Guests.
- Publishing images to ghcr.io via GitHub Actions; multi-arch builds.
- BGG API import of game metadata.
- Cover images.
- CSV/JSON export.
- Live session timer.
- Rating comments.
- Frontend tests (Vitest).

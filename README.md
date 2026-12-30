# simple-board-game-organiser

A small self-hosted web app for a group of players (family, friends, a club) to keep track of its board games: what we own, when we played, for how long, who played, and how each of us rates each game.

> **Status:** v1 complete (M0–M7): setup wizard, players, games catalogue, play sessions, ratings, stats dashboard and backups. See [PLAN.md](PLAN.md) for scope, design and milestones.

## What it does (v1)

- **Setup wizard** on first run to add the first players. More players can be added later in Administration. Everyone can browse; adding, editing, deleting and rating games and sessions needs an admin login on the Administration page (the password is chosen in the wizard, or set with `ADMIN_PASSWORD`).
- **Games catalogue** with player count, estimated duration, labels (for example deck building and roleplay; several per game, with autocomplete and filtering), co-op and travel-friendly flags, a link to the game's page on any website (BoardGameGeek, a shop, …), a link to play it online (for example Board Game Arena) and a picture, which can be fetched from BoardGameGeek, Zacatrus and Board Game Arena links.
- **Play sessions**: date, duration, who played, who won (optional, several for a shared win), and notes.
- **Scoreboards**: all-time winners, with wins, plays and win rate.
- **Ratings** of 1–5 stars, one per member per game. A member can only rate a game after playing it, and can change their rating later.
- **Stats**: most played games, total playtime, average ratings, each member's favourites, and games not played in a while.
- **English and Spanish** UI.

## Tech stack

- **Backend**: Go (standard library `net/http`), SQLite (`modernc.org/sqlite`), `sqlc` and `goose`.
- **Frontend**: Vue 3, Vite, TypeScript, Pico CSS and `vue-i18n`. The frontend is embedded in the Go binary.
- **Deployment**: Docker-first. A single container with the SQLite database on a volume, built for `linux/amd64`.

## Intended use

The app runs on a home network. **Only changes need the admin password; everything is readable without it: do not expose it to the internet.**

## Running it

Requires Docker with the Compose v2 plugin (`docker compose`).

```sh
make docker        # build the image and start it on http://localhost:8080
make docker-down   # stop it (the data volume is kept)
```

### Backup and restore

The database lives in the Docker volume `simple-board-game-organiser_bgdata`, with the downloaded game pictures in its `images/` folder.

The simplest way is the Administration page's "Backup and restore" section: "Download backup" saves the database and pictures as one `.tar.gz` file, and "Restore" replaces **everything** on the site (data, pictures, settings and the admin password) with such a file, up to 100 MB. Older backups are upgraded on restore; backups from a newer version of the app are refused.

With Make, which writes SQL dumps to `backups/` (not committed). It needs `sqlite3` on the host and the Docker app running:

```sh
make backup            # backups/<date>-{games,members,sessions,settings}.sql and backups/<date>-images/
make backup-games      # only backups/<date>-games.sql and -images/ (also -members, -sessions)
make restore-db 2026-12-04
```

- **What each file holds:** `sessions` includes each session's players, its winners and the ratings. `images/` holds the downloaded game pictures; a restore adds them to the app's.
- **What a restore does:** each file *replaces* the rows of its tables. `restore-db` applies that date's files to a copy of the database, then checks that no row points at a missing game, member or session. Only then does it stop the app, swap the copy in, and start the app again.
- **If something goes wrong:** the database from just before the restore is kept as `backups/pre-restore-<time>.db`.
- **Limits:**
  - A second backup on the same day overwrites that day's files.
  - Dumps only restore into the same schema version they were made from.

Alternatively, make backups with the built-in command, which uses SQLite's [`VACUUM INTO`](https://www.sqlite.org/lang_vacuum.html). It is safe while the app is running. Don't copy `app.db` directly: changes still in its `-wal` file would be missing from the copy.

```sh
# Back up and copy the file (and the pictures, written next to it) out of the container
docker compose exec app /app backup /data/backup-$(date +%F).db
docker compose cp app:/data/backup-$(date +%F).db .
docker compose cp app:/data/backup-$(date +%F).db-images .
```

The backup command refuses to overwrite an existing file.

To restore, stop the app, replace `app.db` with the backup, and start the app again. Copy the `-images` folder's files into `/data/images` too; without them, games show their pictures from their websites until "Fetch games pictures" downloads them again:

```sh
docker compose stop app
docker run --rm -v simple-board-game-organiser_bgdata:/data -v "$PWD":/backup:ro alpine:3 \
  sh -c 'rm -f /data/app.db-wal /data/app.db-shm && cp /backup/backup-YYYY-MM-DD.db /data/app.db && chown 65532:65532 /data/app.db'
docker compose start app
```

This overwrites the current data. `65532` is the user the app runs as.

## Development

Requires Go 1.26+, Node.js 22.12+ (Vite 8) and GNU Make.

```sh
make web-install   # install frontend dependencies
make dev           # copy the Docker app's data, then Go API on :8081 + Vite on :5173 (open :5173, also from LAN devices)
make dev-db        # only refresh data/dev.db and data/images from the Docker app
make test          # go vet + go test (against in-memory SQLite)
make generate      # regenerate Go code from internal/db/queries/*.sql (sqlc, via Docker)
make build         # single binary in bin/server, with the frontend embedded
make help          # list all targets
```

The frontend is built into `internal/web/dist` and embedded in the Go binary. That directory is not committed. `make test` and `make dev` create a placeholder there if it is missing, so Go compiles without a Node build. Plain `go test ./...` on a fresh clone fails until you run `make web-stub` or `make web-build`.

Configuration is read from environment variables: `PORT` (default `8080`), `DB_PATH` (default `/data/app.db`), `LOG_LEVEL` (`debug`, `info`, `warn` or `error`; default `info`), `ADMIN_PASSWORD` (optional; when set, it is the Administration password and cannot be changed in the app) and `FLARESOLVERR_URL` (optional, e.g. `http://192.168.1.3:8191`). Game pictures are downloaded, shrunk to 512 px on their longer side and served by the app from an `images` folder next to the database, with long-lived cache headers; the Administration page can turn this off to show them from their websites instead. Downloads only go to public internet addresses and keep only JPEG, PNG, GIF and WebP pictures. The Administration page's "Fetch games pictures" also downloads pictures still shown from their websites, and requests each game's page directly and, when a site answers with a Cloudflare challenge (BoardGameGeek does), reads it through [FlareSolverr](https://github.com/FlareSolverr/FlareSolverr). The FlareSolverr URL set on the Administration page takes precedence over the env var; with neither, games on such sites are reported as needing it. For Docker, put `FLARESOLVERR_URL=…` in a `.env` file next to `compose.yaml`; for `make dev`, export it in your shell. `make dev` and `make run` use `data/dev.db`, which is not committed. If the Docker app is running, `make dev` first replaces `data/dev.db` and `data/images` with a copy of its database and pictures (made with the `backup` command), so you develop against real data without touching it. Changes made in dev are lost on the next `make dev`.

The database schema lives in `internal/db/migrations` as [goose](https://github.com/pressly/goose) migrations. They are embedded in the binary and applied automatically at startup. After changing a migration or a query, run `make generate` and commit the generated code in `internal/db/sqlc`.

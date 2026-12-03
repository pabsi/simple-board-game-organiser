# simple-board-game-organiser

A small self-hosted web app for a family to keep track of its board games: what we own, when we played, for how long, who played, and how each of us rates each game.

> **Status:** M0 (scaffolding) done; it serves a placeholder page. See [PLAN.md](PLAN.md) for scope, design and milestones.

## What it does (v1)

- **Setup wizard** on first run to define the family members. There are no user accounts or logins.
- **Games catalogue** with player count, estimated duration, type (for example deck building or roleplay, with autocomplete), co-op and travel-friendly flags, and a link to the game's BoardGameGeek page.
- **Play sessions**: date, duration, who played, and notes.
- **Ratings** of 1–5 stars, one per member per game. A member can only rate a game after playing it, and can change their rating later.
- **Stats**: most played games, total playtime, average ratings, each member's favourites, and games not played in a while.
- **English and Spanish** UI.

## Tech stack

- **Backend**: Go (standard library `net/http`), SQLite (`modernc.org/sqlite`), `sqlc` and `goose`.
- **Frontend**: Vue 3, Vite, TypeScript, Pico CSS and `vue-i18n`. The frontend is embedded in the Go binary.
- **Deployment**: Docker-first. A single container with the SQLite database on a volume, built for `linux/amd64`.

## Intended use

The app runs on a home network. **It has no authentication: do not expose it to the internet.**

## Running it

Requires Docker with the Compose v2 plugin (`docker compose`).

```sh
make docker        # build the image and start it on http://localhost:8080
make docker-down   # stop it (the data volume is kept)
```

## Development

Requires Go 1.25+, Node.js 22.12+ (Vite 8) and GNU Make.

```sh
make web-install   # install frontend dependencies
make dev           # Go API on :8080 + Vite dev server on :5173 (open :5173)
make test          # go vet + go test
make build         # single binary in bin/server, with the frontend embedded
make help          # list all targets
```

The frontend is built into `internal/web/dist` and embedded in the Go binary. That directory is not committed. `make test` and `make dev` create a placeholder there if it is missing, so Go compiles without a Node build. Plain `go test ./...` on a fresh clone fails until you run `make web-stub` or `make web-build`.

Configuration is read from environment variables: `PORT` (default `8080`) and `LOG_LEVEL` (`debug`, `info`, `warn` or `error`; default `info`).

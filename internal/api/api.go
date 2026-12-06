// Package api implements the HTTP JSON API (PLAN.md §6).
//
// JSON uses snake_case field names. Errors use the envelope
// {"error": {"code", "message", "fields"?}} where code is stable and
// translated by the frontend.
package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
)

// server holds the dependencies shared by the API handlers.
type server struct {
	db *sql.DB
	q  *sqlc.Queries
	// flareSolverrURL (env FLARESOLVERR_URL) is used to fetch game pictures
	// unless the admin settings name another one.
	flareSolverrURL string
}

// NewHandler returns the root HTTP handler: health endpoint, JSON API under
// /api/, and spa for every other GET request.
func NewHandler(db *sql.DB, spa http.Handler, flareSolverrURL string) http.Handler {
	s := &server{db: db, q: sqlc.New(db), flareSolverrURL: flareSolverrURL}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.healthz)

	mux.HandleFunc("GET /api/setup/status", s.setupStatus)
	mux.HandleFunc("POST /api/setup", s.completeSetup)

	mux.HandleFunc("GET /api/admin/settings", s.getAdminSettings)
	mux.Handle("PUT /api/admin/settings", s.requireSetup(s.putAdminSettings))

	mux.HandleFunc("GET /api/members", s.listMembers)
	mux.Handle("POST /api/members", s.requireSetup(s.createMember))
	mux.Handle("PATCH /api/members/{id}", s.requireSetup(s.updateMember))

	mux.HandleFunc("GET /api/games", s.listGames)
	mux.Handle("POST /api/games", s.requireSetup(s.createGame))
	mux.HandleFunc("GET /api/games/{id}", s.getGame)
	mux.Handle("PATCH /api/games/{id}", s.requireSetup(s.updateGame))
	mux.Handle("DELETE /api/games/{id}", s.requireSetup(s.deleteGame))
	mux.Handle("POST /api/games/{id}/fetch-image", s.requireSetup(s.fetchGameImage))
	mux.HandleFunc("GET /api/game-labels", s.listGameLabels)

	mux.HandleFunc("GET /api/games/{id}/ratings", s.listGameRatings)
	mux.Handle("PUT /api/games/{id}/ratings/{memberId}", s.requireSetup(s.putRating))
	mux.Handle("DELETE /api/games/{id}/ratings/{memberId}", s.requireSetup(s.deleteRating))

	mux.HandleFunc("GET /api/stats", s.getStats)
	mux.HandleFunc("GET /api/scoreboard", s.scoreboard)

	mux.HandleFunc("GET /api/sessions", s.listSessions)
	mux.Handle("POST /api/sessions", s.requireSetup(s.createSession))
	mux.HandleFunc("GET /api/sessions/{id}", s.getSession)
	mux.Handle("PATCH /api/sessions/{id}", s.requireSetup(s.updateSession))
	mux.Handle("DELETE /api/sessions/{id}", s.requireSetup(s.deleteSession))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
	})

	// "GET /" would conflict with "/api/" under ServeMux precedence rules
	// (neither pattern is more specific), so the method check is done here.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		spa.ServeHTTP(w, r)
	})
	// Without auth, this is what stops another website from writing through the browser (CSRF).
	return http.NewCrossOriginProtection().Handler(mux)
}

// healthz reports whether the server can reach its database.
func (s *server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.PingContext(ctx); err != nil {
		slog.Error("healthz: database ping failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "db_unavailable", "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// inTx runs fn in a transaction, committing on success.
func (s *server) inTx(ctx context.Context, fn func(q *sqlc.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// now returns the current time in the stored timestamp format (R11).
func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

var errNotFound = errors.New("not found")

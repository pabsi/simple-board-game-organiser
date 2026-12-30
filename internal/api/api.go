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
	"sync"
	"time"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
	"github.com/pabsi/simple-board-game-organiser/internal/images"
)

// server holds the dependencies shared by the API handlers.
type server struct {
	db *sql.DB
	q  *sqlc.Queries
	// flareSolverrURL (env FLARESOLVERR_URL) is used to fetch game pictures
	// unless the admin settings name another one.
	flareSolverrURL string
	// envPasswordHash is ADMIN_PASSWORD hashed at start; when set it wins over the stored password.
	envPasswordHash string
	// images holds the downloaded game pictures; imagesMu orders saving a file and
	// recording it against deleting files no game uses.
	images   images.Store
	imagesMu sync.Mutex
}

// NewHandler returns the root HTTP handler: health endpoint, JSON API under
// /api/, downloaded game pictures (kept in imagesDir) under /images/, and spa
// for every other GET request. adminPassword (env ADMIN_PASSWORD) may be empty:
// the password is then set in the app.
func NewHandler(db *sql.DB, spa http.Handler, imagesDir, flareSolverrURL, adminPassword string) (http.Handler, error) {
	s := &server{db: db, q: sqlc.New(db), flareSolverrURL: flareSolverrURL, images: images.Store{Dir: imagesDir}}
	if err := s.forgetMissingImages(context.Background()); err != nil {
		slog.Error("check downloaded game images", "err", err) // not fatal: pictures may show broken until fixed
	}
	if adminPassword != "" {
		hash, err := hashPassword(adminPassword)
		if err != nil {
			return nil, err
		}
		s.envPasswordHash = hash
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.healthz)
	mux.Handle("GET /images/{name}", s.images)

	mux.HandleFunc("GET /api/setup/status", s.setupStatus)
	mux.HandleFunc("POST /api/setup", s.completeSetup)

	mux.HandleFunc("GET /api/admin/status", s.adminStatus)
	mux.HandleFunc("POST /api/admin/login", s.adminLogin)
	mux.HandleFunc("POST /api/admin/logout", s.adminLogout)
	mux.Handle("PUT /api/admin/password", s.requireSetup(s.changeAdminPassword))
	mux.HandleFunc("GET /api/admin/settings", s.requireAdmin(s.getAdminSettings))
	mux.Handle("PUT /api/admin/settings", s.requireSetup(s.requireAdmin(s.putAdminSettings)))
	mux.HandleFunc("GET /api/admin/backup", s.requireAdmin(s.exportBackup))
	mux.Handle("POST /api/admin/restore", s.requireSetup(s.requireAdmin(s.restoreBackup)))

	mux.HandleFunc("GET /api/members", s.listMembers)
	mux.Handle("POST /api/members", s.requireSetup(s.requireAdmin(s.createMember)))
	mux.Handle("PATCH /api/members/{id}", s.requireSetup(s.requireAdmin(s.updateMember)))
	mux.Handle("DELETE /api/members/{id}", s.requireSetup(s.requireAdmin(s.deleteMember)))

	mux.HandleFunc("GET /api/games", s.listGames)
	mux.Handle("POST /api/games", s.requireSetup(s.requireAdmin(s.createGame)))
	mux.HandleFunc("GET /api/games/{id}", s.getGame)
	mux.Handle("PATCH /api/games/{id}", s.requireSetup(s.requireAdmin(s.updateGame)))
	mux.Handle("DELETE /api/games/{id}", s.requireSetup(s.requireAdmin(s.deleteGame)))
	mux.Handle("POST /api/games/{id}/fetch-image", s.requireSetup(s.requireAdmin(s.fetchGameImage)))
	mux.Handle("POST /api/games/{id}/download-image", s.requireSetup(s.requireAdmin(s.downloadGameImage)))
	mux.HandleFunc("GET /api/game-labels", s.listGameLabels)

	mux.HandleFunc("GET /api/games/{id}/ratings", s.listGameRatings)
	mux.Handle("PUT /api/games/{id}/ratings/{memberId}", s.requireSetup(s.requireAdmin(s.putRating)))
	mux.Handle("DELETE /api/games/{id}/ratings/{memberId}", s.requireSetup(s.requireAdmin(s.deleteRating)))

	mux.HandleFunc("GET /api/stats", s.getStats)
	mux.HandleFunc("GET /api/scoreboard", s.scoreboard)

	mux.HandleFunc("GET /api/sessions", s.listSessions)
	mux.Handle("POST /api/sessions", s.requireSetup(s.requireAdmin(s.createSession)))
	mux.HandleFunc("GET /api/sessions/{id}", s.getSession)
	mux.Handle("PATCH /api/sessions/{id}", s.requireSetup(s.requireAdmin(s.updateSession)))
	mux.Handle("DELETE /api/sessions/{id}", s.requireSetup(s.requireAdmin(s.deleteSession)))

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
	// Stops another website from writing through the browser (CSRF), with or without the admin cookie.
	return http.NewCrossOriginProtection().Handler(mux), nil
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

package db_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pabsi/simple-board-game-organiser/internal/db"
	"github.com/pabsi/simple-board-game-organiser/internal/db/dbtest"
	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
)

func TestMigrationsCreateSchema(t *testing.T) {
	conn := dbtest.New(t)

	want := []string{"games", "members", "ratings", "session_players", "sessions", "settings"}
	rows, err := conn.Query(`SELECT name FROM sqlite_schema
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name != 'goose_db_version'
		ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		got = append(got, name)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("tables = %v, want %v", got, want)
	}
}

func TestPragmas(t *testing.T) {
	conn := dbtest.New(t)

	var fk int
	if err := conn.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Errorf("foreign_keys = %d, want 1", fk)
	}
}

func TestFileDatabaseUsesWALAndReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	ctx := context.Background()

	conn, err := db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	var mode string
	if err := conn.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
	conn.Close()

	// Re-opening applies no migrations twice and keeps the schema.
	conn, err = db.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer conn.Close()
	var version int64
	if err := conn.QueryRow("SELECT MAX(version_id) FROM goose_db_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 4 {
		t.Errorf("schema version = %d, want 4", version)
	}
}

func TestSettingsQueries(t *testing.T) {
	q := sqlc.New(dbtest.New(t))
	ctx := context.Background()

	if _, err := q.GetSetting(ctx, "setup_completed"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("GetSetting on empty table: err = %v, want sql.ErrNoRows", err)
	}
	for _, v := range []string{"false", "true"} { // second call exercises the upsert
		if err := q.SetSetting(ctx, sqlc.SetSettingParams{Key: "setup_completed", Value: v}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := q.GetSetting(ctx, "setup_completed")
	if err != nil {
		t.Fatal(err)
	}
	if got != "true" {
		t.Errorf("setup_completed = %q, want true", got)
	}
}

// exec runs a statement and fails the test on error.
func exec(t *testing.T, conn *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := conn.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// mustFail runs a statement that must be rejected with an error containing want.
func mustFail(t *testing.T, conn *sql.DB, want, query string, args ...any) {
	t.Helper()
	_, err := conn.Exec(query, args...)
	if err == nil {
		t.Fatalf("%s: succeeded, want error containing %q", query, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: error = %v, want it to contain %q", query, err, want)
	}
}

func TestConstraints(t *testing.T) {
	conn := dbtest.New(t)
	exec(t, conn, `INSERT INTO members (id, name) VALUES (1, 'Ana')`)
	exec(t, conn, `INSERT INTO games (id, name) VALUES (1, 'Catan')`)

	t.Run("names are unique case-insensitively", func(t *testing.T) {
		mustFail(t, conn, "UNIQUE", `INSERT INTO members (name) VALUES ('ana')`)
		mustFail(t, conn, "UNIQUE", `INSERT INTO games (name) VALUES ('CATAN')`)
	})
	t.Run("blank names are rejected", func(t *testing.T) {
		mustFail(t, conn, "CHECK", `INSERT INTO members (name) VALUES ('  ')`)
	})
	t.Run("player counts", func(t *testing.T) {
		mustFail(t, conn, "CHECK", `INSERT INTO games (name, min_players) VALUES ('X', 0)`)
		mustFail(t, conn, "CHECK", `INSERT INTO games (name, min_players, max_players) VALUES ('X', 4, 2)`)
	})
	t.Run("boolean flags are 0 or 1", func(t *testing.T) {
		mustFail(t, conn, "CHECK", `INSERT INTO games (name, portable) VALUES ('X', 2)`)
	})
	t.Run("strict typing", func(t *testing.T) {
		mustFail(t, conn, "cannot store TEXT value in INTEGER column", `INSERT INTO games (name, est_minutes) VALUES ('X', 'ninety')`)
	})
	t.Run("played_on must be a valid date", func(t *testing.T) {
		mustFail(t, conn, "CHECK", `INSERT INTO sessions (game_id, played_on, duration_minutes) VALUES (1, '2026-13-01', 30)`)
		mustFail(t, conn, "CHECK", `INSERT INTO sessions (game_id, played_on, duration_minutes) VALUES (1, '2026-02-30', 30)`)
		mustFail(t, conn, "CHECK", `INSERT INTO sessions (game_id, played_on, duration_minutes) VALUES (1, '3 Dec 2026', 30)`)
		exec(t, conn, `INSERT INTO sessions (game_id, played_on, duration_minutes) VALUES (1, '2024-02-29', 30)`)
		mustFail(t, conn, "CHECK", `INSERT INTO sessions (game_id, played_on, duration_minutes) VALUES (1, '2026-12-03', 0)`)
	})
	t.Run("foreign keys are enforced", func(t *testing.T) {
		mustFail(t, conn, "FOREIGN KEY", `INSERT INTO sessions (game_id, played_on, duration_minutes) VALUES (99, '2026-12-03', 30)`)
	})
	t.Run("created_at defaults to UTC RFC 3339", func(t *testing.T) {
		var createdAt string
		if err := conn.QueryRow(`SELECT created_at FROM members WHERE id = 1`).Scan(&createdAt); err != nil {
			t.Fatal(err)
		}
		if len(createdAt) != len("2006-01-02T15:04:05Z") || !strings.HasSuffix(createdAt, "Z") {
			t.Errorf("created_at = %q, want YYYY-MM-DDTHH:MM:SSZ", createdAt)
		}
	})
}

func TestRatingsRequirePlay(t *testing.T) {
	conn := dbtest.New(t)
	exec(t, conn, `INSERT INTO members (id, name) VALUES (1, 'Ana'), (2, 'Luis')`)
	exec(t, conn, `INSERT INTO games (id, name) VALUES (1, 'Catan'), (2, 'Azul')`)

	// R5: no play yet, so no rating.
	mustFail(t, conn, "rating_requires_play", `INSERT INTO ratings (member_id, game_id, stars) VALUES (1, 1, 4)`)

	exec(t, conn, `INSERT INTO sessions (id, game_id, played_on, duration_minutes) VALUES (1, 1, '2026-12-03', 60)`)
	exec(t, conn, `INSERT INTO session_players (session_id, member_id) VALUES (1, 1)`)

	// Ana played Catan: allowed. Luis did not: rejected.
	exec(t, conn, `INSERT INTO ratings (member_id, game_id, stars) VALUES (1, 1, 4)`)
	mustFail(t, conn, "rating_requires_play", `INSERT INTO ratings (member_id, game_id, stars) VALUES (2, 1, 4)`)

	// R6: one rating per member and game; re-rating is an upsert.
	exec(t, conn, `INSERT INTO ratings (member_id, game_id, stars) VALUES (1, 1, 5)
		ON CONFLICT (member_id, game_id) DO UPDATE SET stars = excluded.stars`)
	var stars int
	if err := conn.QueryRow(`SELECT stars FROM ratings WHERE member_id = 1 AND game_id = 1`).Scan(&stars); err != nil {
		t.Fatal(err)
	}
	if stars != 5 {
		t.Errorf("stars = %d, want 5", stars)
	}

	// Stars out of range.
	mustFail(t, conn, "CHECK", `UPDATE ratings SET stars = 6 WHERE member_id = 1 AND game_id = 1`)

	// Moving a rating to a game the member has not played is rejected.
	mustFail(t, conn, "rating_requires_play", `UPDATE ratings SET game_id = 2 WHERE member_id = 1 AND game_id = 1`)

	// R7: deleting the only session keeps the rating; deleting cascades to players.
	exec(t, conn, `DELETE FROM sessions WHERE id = 1`)
	var players, ratings int
	conn.QueryRow(`SELECT COUNT(*) FROM session_players`).Scan(&players)
	conn.QueryRow(`SELECT COUNT(*) FROM ratings`).Scan(&ratings)
	if players != 0 || ratings != 1 {
		t.Errorf("after session delete: session_players = %d (want 0), ratings = %d (want 1)", players, ratings)
	}
}

func TestGameWithSessionsCannotBeDeleted(t *testing.T) {
	conn := dbtest.New(t)
	exec(t, conn, `INSERT INTO games (id, name) VALUES (1, 'Catan')`)
	exec(t, conn, `INSERT INTO sessions (game_id, played_on, duration_minutes) VALUES (1, '2026-12-03', 60)`)

	// R3
	mustFail(t, conn, "FOREIGN KEY", `DELETE FROM games WHERE id = 1`)
}

func TestBackup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conn, err := db.Open(ctx, filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	exec(t, conn, `INSERT INTO games (name) VALUES ('Catan')`)

	backupPath := filepath.Join(dir, "backup.db")
	if err := db.Backup(ctx, conn, backupPath); err != nil {
		t.Fatal(err)
	}
	// SQLite will not overwrite an existing backup.
	if err := db.Backup(ctx, conn, backupPath); err == nil {
		t.Error("second backup to the same path succeeded, want error")
	}

	restored, err := db.Open(ctx, backupPath)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer restored.Close()
	var name string
	if err := restored.QueryRow(`SELECT name FROM games`).Scan(&name); err != nil || name != "Catan" {
		t.Errorf("backup game = %q, err %v; want Catan", name, err)
	}
}

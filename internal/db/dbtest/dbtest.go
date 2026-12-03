// Package dbtest provides a migrated in-memory database for tests.
package dbtest

import (
	"database/sql"
	"testing"

	"github.com/pabsi/simple-board-game-organiser/internal/db"
)

// New returns a fresh, fully migrated in-memory database that is closed when
// the test ends.
func New(t testing.TB) *sql.DB {
	t.Helper()
	conn, err := db.Open(t.Context(), db.Memory)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

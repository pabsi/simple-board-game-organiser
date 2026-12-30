// Package db opens the SQLite database and applies the embedded migrations.
//
// Queries live in queries/*.sql and are compiled to Go by sqlc into the sqlc
// sub-package (`make generate`).
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"

	"github.com/pressly/goose/v3"
	"modernc.org/sqlite" // also registers the "sqlite" database/sql driver
)

//go:embed migrations/*.sql
var migrations embed.FS

// Memory is the path that opens a private in-memory database, for tests.
const Memory = ":memory:"

// Open opens the SQLite database at path and applies all pending migrations.
//
// Every connection gets trusted_schema=OFF, foreign_keys=ON (off by default in SQLite,
// https://www.sqlite.org/foreignkeys.html), WAL journal mode
// (https://www.sqlite.org/wal.html), a 5 s busy timeout, and IMMEDIATE
// transactions so a transaction that later writes does not fail with
// SQLITE_BUSY when upgrading its lock.
//
// For path == Memory the pool is limited to one connection, because each
// connection to ":memory:" is a separate, empty database.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	// Restored backups come from outside: functions in their schema may not have side effects
	// (https://www.sqlite.org/security.html).
	q.Add("_pragma", "trusted_schema(0)")
	q.Add("_txlock", "immediate")
	if path != Memory {
		q.Add("_pragma", "journal_mode(WAL)")
		q.Add("_pragma", "synchronous(NORMAL)")
	}
	dsn := "file:" + path + "?" + q.Encode()

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if path == Memory {
		db.SetMaxOpenConns(1)
		db.SetConnMaxLifetime(0)
		db.SetConnMaxIdleTime(0)
	}

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect %s: %w", path, err)
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func newProvider(db *sql.DB) (*goose.Provider, error) {
	fsys, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, fsys)
	if err != nil {
		return nil, fmt.Errorf("init migrations: %w", err)
	}
	return provider, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	provider, err := newProvider(db)
	if err != nil {
		return err
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	for _, r := range results {
		slog.Debug("migration applied", "version", r.Source.Version, "file", r.Source.Path, "duration", r.Duration)
	}
	if len(results) > 0 {
		slog.Info("migrations applied", "count", len(results))
	}
	return nil
}

// Backup writes a consistent copy of the database to path with VACUUM INTO
// (https://www.sqlite.org/lang_vacuum.html). It is safe while the server is
// running. SQLite refuses to overwrite an existing non-empty file.
func Backup(ctx context.Context, conn *sql.DB, path string) error {
	if _, err := conn.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return fmt.Errorf("backup to %s: %w", path, err)
	}
	return nil
}

// ErrBackupTooNew is returned by CheckBackup for a database written by a newer
// version of the app, whose schema this version does not know.
var ErrBackupTooNew = errors.New("backup is from a newer version of the app")

// CheckBackup reports whether path holds an intact database of this app that
// Restore can use: it passes SQLite's quick_check and its schema version is not
// newer than this app's migrations.
func CheckBackup(ctx context.Context, path string) error {
	conn, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=trusted_schema(0)")
	if err != nil {
		return err
	}
	defer conn.Close()
	var check string
	if err := conn.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check); err != nil {
		return fmt.Errorf("not a SQLite database: %w", err)
	}
	if check != "ok" {
		return fmt.Errorf("damaged database: %s", check)
	}
	provider, err := newProvider(conn)
	if err != nil {
		return err
	}
	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("not a database of this app: %w", err)
	}
	sources := provider.ListSources()
	if version > sources[len(sources)-1].Version {
		return ErrBackupTooNew
	}
	return nil
}

// Restore replaces the whole database behind conn with the one at path (checked
// with CheckBackup), using SQLite's online backup API in reverse
// (https://www.sqlite.org/backup.html): one transaction, safe while the server
// runs. It then applies pending migrations, so an older backup is brought up to date.
func Restore(ctx context.Context, conn *sql.DB, path string) error {
	c, err := conn.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	err = c.Raw(func(dc any) error {
		r, ok := dc.(interface {
			NewRestore(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("the SQLite driver cannot restore")
		}
		b, err := r.NewRestore("file:" + path + "?mode=ro")
		if err != nil {
			return err
		}
		if _, err := b.Step(-1); err != nil {
			b.Finish()
			return err
		}
		return b.Finish()
	})
	if err != nil {
		return fmt.Errorf("restore from %s: %w", path, err)
	}
	return migrate(ctx, conn)
}

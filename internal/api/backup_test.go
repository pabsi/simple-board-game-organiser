package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pabsi/simple-board-game-organiser/internal/db"
)

// targz packs files, in order, as a .tar.gz.
func targz(t *testing.T, files ...[2]string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: f[0], Mode: 0o644, Size: int64(len(f[1]))}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(f[1]))
	}
	tw.Close()
	gz.Close()
	return buf.String()
}

// untargz returns the files of a .tar.gz by name.
func untargz(t *testing.T, data string) map[string]string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader([]byte(data)))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	files := map[string]string{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		files[hdr.Name] = string(b)
	}
}

func TestBackupRestore(t *testing.T) {
	var pic bytes.Buffer
	jpeg.Encode(&pic, image.NewGray(image.Rect(0, 0, 2, 2)), nil)
	orig := downloadImage
	downloadImage = func(context.Context, string) ([]byte, string, error) { return pic.Bytes(), "jpg", nil }
	t.Cleanup(func() { downloadImage = orig })

	// A file database in WAL mode, as in production.
	dataDir := t.TempDir()
	conn, err := db.Open(t.Context(), filepath.Join(dataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	imagesDir := filepath.Join(dataDir, "images")
	os.Mkdir(imagesDir, 0o755)
	raw, err := NewHandler(conn, stubSPA, imagesDir, "", testAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	h := asAdmin(t, raw)
	completeSetup(t, h, "Ana")
	catan := createGame(t, h, map[string]any{"name": "Catan", "image": picA})

	expect(t, do(t, raw, http.MethodGet, "/api/admin/backup", nil), http.StatusUnauthorized)
	expect(t, do(t, raw, http.MethodPost, "/api/admin/restore", ""), http.StatusUnauthorized)

	rec := do(t, h, http.MethodGet, "/api/admin/backup", nil)
	expect(t, rec, http.StatusOK)
	backup := rec.Body.String()
	files := untargz(t, backup)
	picName := filepath.Base(*catan.Image)
	if len(files) != 2 || files["images/"+picName] != pic.String() || files["database.sqlite"] == "" {
		t.Fatalf("backup holds %d files; want database.sqlite and images/%s", len(files), picName)
	}

	// Changes after the backup: Catan and its picture deleted, Azul added.
	expect(t, do(t, h, http.MethodDelete, "/api/games/1", nil), http.StatusNoContent)
	createGame(t, h, map[string]any{"name": "Azul"})
	if _, err := os.Stat(filepath.Join(imagesDir, picName)); err == nil {
		t.Fatal("Catan's picture kept after deleting it")
	}

	// Bad files are refused and change nothing.
	tooNew := filepath.Join(t.TempDir(), "new.db")
	os.WriteFile(tooNew, []byte(files["database.sqlite"]), 0o644)
	editDB(t, tooNew, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (9999, 1)")
	newDB, _ := os.ReadFile(tooNew)
	badLink := filepath.Join(t.TempDir(), "bad.db")
	os.WriteFile(badLink, []byte(files["database.sqlite"]), 0o644)
	editDB(t, badLink, "UPDATE games SET link = 'javascript:alert(1)'")
	badDB, _ := os.ReadFile(badLink)
	for name, body := range map[string]string{
		"not gzip":        "hello",
		"no database":     targz(t, [2]string{"images/" + picName, pic.String()}),
		"path escape":     targz(t, [2]string{"database.sqlite", files["database.sqlite"]}, [2]string{"../evil", "x"}),
		"renamed picture": targz(t, [2]string{"database.sqlite", files["database.sqlite"]}, [2]string{"images/" + fileOf(picB), pic.String()}),
		"not a picture":   targz(t, [2]string{"database.sqlite", files["database.sqlite"]}, [2]string{"images/" + fileOf(picB), picB}),
		"not sqlite":      targz(t, [2]string{"database.sqlite", "hello"}),
		"javascript link": targz(t, [2]string{"database.sqlite", string(badDB)}),
	} {
		expectError(t, do(t, h, http.MethodPost, "/api/admin/restore", body), http.StatusUnprocessableEntity, "invalid_backup")
		if got := listGames(t, h, ""); !reflect.DeepEqual(got, []string{"Azul"}) {
			t.Fatalf("%s: games = %v after a refused restore", name, got)
		}
	}
	expectError(t, do(t, h, http.MethodPost, "/api/admin/restore", targz(t, [2]string{"database.sqlite", string(newDB)})),
		http.StatusUnprocessableEntity, "backup_too_new")

	// Restoring puts back exactly what the backup held.
	expect(t, do(t, h, http.MethodPost, "/api/admin/restore", backup), http.StatusNoContent)
	if got := listGames(t, h, ""); !reflect.DeepEqual(got, []string{"Catan"}) {
		t.Fatalf("games after restore = %v, want [Catan]", got)
	}
	rec = do(t, raw, http.MethodGet, *catan.Image, nil)
	expect(t, rec, http.StatusOK)
	if rec.Body.String() != pic.String() {
		t.Error("Catan's picture not restored")
	}
	var mode string
	conn.QueryRow("PRAGMA journal_mode").Scan(&mode)
	if mode != "wal" {
		t.Errorf("journal_mode after restore = %q, want wal", mode)
	}
}

// editDB runs query on the database file at path.
func editDB(t *testing.T, path, query string) {
	t.Helper()
	c, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Exec(query); err != nil {
		t.Fatal(err)
	}
}

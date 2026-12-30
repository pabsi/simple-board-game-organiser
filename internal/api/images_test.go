package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pabsi/simple-board-game-organiser/internal/db/dbtest"
)

const (
	picA      = "https://example.com/a.jpg"
	picB      = "https://example.com/b.jpg"
	picBroken = "https://example.com/broken.jpg"
)

// stubDownloads makes each picture's content its URL, so each URL gets its own file,
// and fails for picBroken. It returns the number of downloads tried.
func stubDownloads(t *testing.T) *int {
	calls := 0
	orig := downloadImage
	downloadImage = func(_ context.Context, url string) ([]byte, string, error) {
		calls++
		if url == picBroken {
			return nil, "", errors.New("HTTP 403")
		}
		return []byte(url), "jpg", nil
	}
	t.Cleanup(func() { downloadImage = orig })
	return &calls
}

// fileOf is the stored name of the stub picture downloaded from url.
func fileOf(url string) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:]) + ".jpg"
}

func TestDownloadedGameImages(t *testing.T) {
	calls := stubDownloads(t)
	conn := dbtest.New(t)
	dir := t.TempDir()
	raw, err := NewHandler(conn, stubSPA, dir, "", testAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	h := asAdmin(t, raw)
	completeSetup(t, h, "Ana")
	stored := func(url string) bool {
		_, err := os.Stat(filepath.Join(dir, fileOf(url)))
		return err == nil
	}
	getGame := func(id string) gameJSON {
		rec := do(t, h, http.MethodGet, "/api/games/"+id, nil)
		expect(t, rec, http.StatusOK)
		return decode[gameJSON](t, rec)
	}

	// A new game's picture is downloaded and served from here; the form still edits the URL.
	g := createGame(t, h, map[string]any{"name": "Catan", "image": picA})
	if g.Image == nil || *g.Image != "/images/"+fileOf(picA) || g.ImageSource == nil || *g.ImageSource != picA || g.ImageDownloadFailed {
		t.Fatalf("created = image %v, source %v, failed %v; want the local copy of %s", g.Image, g.ImageSource, g.ImageDownloadFailed, picA)
	}
	rec := do(t, raw, http.MethodGet, *g.Image, nil) // anyone may read pictures
	expect(t, rec, http.StatusOK)
	if rec.Body.String() != picA || rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Errorf("served %q with Cache-Control %q", rec.Body.String(), rec.Header().Get("Cache-Control"))
	}

	// Two games with the same picture share one file; it goes once neither uses it.
	createGame(t, h, map[string]any{"name": "Azul", "image": picA})
	expect(t, do(t, h, http.MethodPatch, "/api/games/1", map[string]any{"image": picB}), http.StatusOK)
	if !stored(picA) || !stored(picB) {
		t.Fatalf("after changing game 1's picture: a stored %v, b stored %v; want both", stored(picA), stored(picB))
	}
	expect(t, do(t, h, http.MethodDelete, "/api/games/2", nil), http.StatusNoContent)
	if stored(picA) {
		t.Error("a still stored after its last game was deleted")
	}

	// Other edits do not download again.
	before := *calls
	expect(t, do(t, h, http.MethodPatch, "/api/games/1", map[string]any{"name": "Catan 2"}), http.StatusOK)
	if *calls != before {
		t.Error("renaming the game downloaded its picture again")
	}

	// A failed download keeps the external picture and says so.
	g = createGame(t, h, map[string]any{"name": "Dixit", "image": picBroken})
	if !g.ImageDownloadFailed || g.Image == nil || *g.Image != picBroken {
		t.Errorf("broken download = image %v, failed %v; want the external URL and failed", g.Image, g.ImageDownloadFailed)
	}
	expectError(t, do(t, h, http.MethodPost, "/api/games/"+strconv.FormatInt(g.ID, 10)+"/download-image", nil), http.StatusBadGateway, "image_download_failed")

	// Turning downloads off shows the external pictures and deletes the copies.
	settings := adminSettings{ZacatrusFetchMetadata: true, BGAFetchMetadata: true}
	expect(t, do(t, h, http.MethodPut, "/api/admin/settings", settings), http.StatusOK)
	if g := getGame("1"); *g.Image != picB || stored(picB) {
		t.Errorf("downloads off: image %q, b stored %v; want the external URL and no file", *g.Image, stored(picB))
	}
	expectError(t, do(t, h, http.MethodPost, "/api/games/1/download-image", nil), http.StatusConflict, "image_download_disabled")
	if g := createGame(t, h, map[string]any{"name": "Root", "image": picA}); *g.Image != picA {
		t.Errorf("downloads off: new game image %q, want the external URL", *g.Image)
	}

	// Back on, an existing game's picture is downloaded on request (the Admin page's button).
	settings.DownloadImages = true
	expect(t, do(t, h, http.MethodPut, "/api/admin/settings", settings), http.StatusOK)
	rec = do(t, h, http.MethodPost, "/api/games/1/download-image", nil)
	expect(t, rec, http.StatusOK)
	if got := decode[map[string]string](t, rec)["image"]; got != "/images/"+fileOf(picB) {
		t.Errorf("download-image = %q, want the local copy", got)
	}

	// A copy whose file went missing (e.g. a database restored without its pictures) is forgotten at start.
	if err := os.Remove(filepath.Join(dir, fileOf(picB))); err != nil {
		t.Fatal(err)
	}
	raw, err = NewHandler(conn, stubSPA, dir, "", testAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	h = asAdmin(t, raw)
	if g := getGame("1"); *g.Image != picB {
		t.Errorf("missing file: image %q, want the external URL", *g.Image)
	}
}

func TestImagesRouteRejectsOtherFiles(t *testing.T) {
	h := newTestHandler(t)
	for _, path := range []string{"/images/app.db", "/images/..%2f..%2fetc%2fpasswd", "/images/" + fileOf(picA)} {
		if rec := do(t, h, http.MethodGet, path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", path, rec.Code)
		}
	}
}

// Fetching the same picture again keeps it served from here.
func TestFetchSamePictureKeepsLocalCopy(t *testing.T) {
	stubDownloads(t)
	orig := findImage
	findImage = func(context.Context, string, string, string) (string, error) { return picA, nil }
	t.Cleanup(func() { findImage = orig })
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	createGame(t, h, map[string]any{"name": "Catan", "link": "https://boardgamegeek.com/boardgame/13"})
	for range 2 {
		rec := do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil)
		expect(t, rec, http.StatusOK)
		if got := decode[map[string]string](t, rec)["image"]; got != "/images/"+fileOf(picA) {
			t.Fatalf("fetch-image = %q, want the local copy", got)
		}
	}
	rec := do(t, h, http.MethodGet, "/api/games/1", nil)
	expect(t, rec, http.StatusOK)
	if g := decode[gameJSON](t, rec); *g.Image != "/images/"+fileOf(picA) {
		t.Fatalf("stored image = %q, want the local copy", *g.Image)
	}
	expect(t, do(t, h, http.MethodGet, "/images/"+fileOf(picA), nil), http.StatusOK)
}

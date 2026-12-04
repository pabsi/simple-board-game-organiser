package api

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/pabsi/simple-board-game-organiser/internal/db/dbtest"
	"github.com/pabsi/simple-board-game-organiser/internal/scrape"
)

const testImage = "https://cf.geekdo-images.com/x/pic1.jpg"

func TestGameImageField(t *testing.T) {
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")

	g := createGame(t, h, map[string]any{"name": "Catan", "image": " " + testImage + " "})
	if g.Image == nil || *g.Image != testImage {
		t.Fatalf("image = %v, want trimmed %q", g.Image, testImage)
	}
	for _, bad := range []string{"http://example.com/a.jpg", "javascript:alert(1)", "/a.jpg"} {
		e := expectError(t, do(t, h, http.MethodPatch, "/api/games/1", map[string]any{"image": bad}), http.StatusBadRequest, "validation_failed")
		if e.Fields["image"] != "invalid_https_url" {
			t.Errorf("%q: fields = %v, want image invalid_https_url", bad, e.Fields)
		}
	}
	rec := do(t, h, http.MethodPatch, "/api/games/1", map[string]any{"image": ""})
	expect(t, rec, http.StatusOK)
	if g := decode[gameJSON](t, rec); g.Image != nil {
		t.Errorf("image = %q after clearing, want null", *g.Image)
	}
}

// stubFindImage replaces the scraper for the test. It succeeds for page 1 and
// records the FlareSolverr URL it is given.
func stubFindImage(t *testing.T) *string {
	var gotFS string
	orig := findImage
	findImage = func(_ context.Context, link, flareSolverrURL string) (string, error) {
		gotFS = flareSolverrURL
		if link == "https://boardgamegeek.com/boardgame/1" {
			return testImage, nil
		}
		return "", errors.New("page not found")
	}
	t.Cleanup(func() { findImage = orig })
	return &gotFS
}

func TestFetchGameImage(t *testing.T) {
	stubFindImage(t)
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	createGame(t, h, map[string]any{"name": "Catan", "link": "https://boardgamegeek.com/boardgame/1"})
	createGame(t, h, map[string]any{"name": "Azul", "link": "https://zacatrus.es/azul.html"})
	createGame(t, h, map[string]any{"name": "Uno"})
	createGame(t, h, map[string]any{"name": "Hive", "link": "https://example.com/hive"})

	expect(t, do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil), http.StatusOK)
	rec := do(t, h, http.MethodGet, "/api/games/1", nil)
	if g := decode[gameJSON](t, rec); g.Image == nil || *g.Image != testImage {
		t.Errorf("stored image = %v, want %q", g.Image, testImage)
	}

	expectError(t, do(t, h, http.MethodPost, "/api/games/2/fetch-image", nil), http.StatusBadGateway, "image_fetch_failed")
	expectError(t, do(t, h, http.MethodPost, "/api/games/3/fetch-image", nil), http.StatusConflict, "game_has_no_link")
	expectError(t, do(t, h, http.MethodPost, "/api/games/4/fetch-image", nil), http.StatusUnprocessableEntity, "unsupported_site")
	expectError(t, do(t, h, http.MethodPost, "/api/games/99/fetch-image", nil), http.StatusNotFound, "game_not_found")
}

func TestFetchGameImageChallengeWithoutFlareSolverr(t *testing.T) {
	orig := findImage
	findImage = func(context.Context, string, string) (string, error) { return "", scrape.ErrChallenge }
	t.Cleanup(func() { findImage = orig })
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	createGame(t, h, map[string]any{"name": "Catan", "link": "https://boardgamegeek.com/boardgame/1"})
	expectError(t, do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil), http.StatusServiceUnavailable, "image_fetch_unavailable")
}

func TestFetchGameImageFlareSolverrSetting(t *testing.T) {
	gotFS := stubFindImage(t)
	h := NewHandler(dbtest.New(t), stubSPA, "http://env:8191") // as from FLARESOLVERR_URL
	completeSetup(t, h, "Ana")
	createGame(t, h, map[string]any{"name": "Catan", "link": "https://boardgamegeek.com/boardgame/1"})

	expect(t, do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil), http.StatusOK)
	if *gotFS != "http://env:8191" {
		t.Errorf("flaresolverr = %q, want the env value", *gotFS)
	}
	// The admin setting wins over the env var.
	expect(t, do(t, h, http.MethodPut, "/api/admin/settings", adminSettings{FlareSolverrURL: "http://admin:8191"}), http.StatusOK)
	expect(t, do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil), http.StatusOK)
	if *gotFS != "http://admin:8191" {
		t.Errorf("flaresolverr = %q, want the admin setting", *gotFS)
	}
}

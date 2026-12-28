package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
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
	findImage = func(_ context.Context, link, flareSolverrURL, _ string) (string, error) {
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

// BGG wins over the other sites; the others are tried link first, each only while its switch is on.
func TestFetchGameImageSources(t *testing.T) {
	var tried []string
	orig := findImage
	findImage = func(_ context.Context, link, _, _ string) (string, error) {
		tried = append(tried, link)
		if strings.Contains(link, "fail") {
			return "", errors.New("page not found")
		}
		return testImage, nil
	}
	t.Cleanup(func() { findImage = orig })
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	const (
		bgg      = "https://boardgamegeek.com/boardgame/1"
		zacatrus = "https://zacatrus.es/fail.html"
		bga      = "https://en.boardgamearena.com/gamepanel?game=catan"
	)
	createGame(t, h, map[string]any{"name": "A", "link": zacatrus, "online_game_url": bgg})
	createGame(t, h, map[string]any{"name": "B", "link": zacatrus, "online_game_url": bga})
	createGame(t, h, map[string]any{"name": "C", "online_game_url": bga})
	createGame(t, h, map[string]any{"name": "D", "link": "https://example.com/d", "online_game_url": "https://example.com/play"})

	fetch := func(id int) *httptest.ResponseRecorder {
		tried = nil
		return do(t, h, http.MethodPost, "/api/games/"+strconv.Itoa(id)+"/fetch-image", nil)
	}
	expect(t, fetch(1), http.StatusOK)
	if len(tried) != 1 || tried[0] != bgg {
		t.Errorf("BGG online URL: tried %v, want only %s", tried, bgg)
	}
	expect(t, fetch(2), http.StatusOK)
	if len(tried) != 2 || tried[0] != zacatrus || tried[1] != bga {
		t.Errorf("failing link: tried %v, want %s then %s", tried, zacatrus, bga)
	}
	expectError(t, fetch(4), http.StatusUnprocessableEntity, "unsupported_site")

	expect(t, do(t, h, http.MethodPut, "/api/admin/settings", adminSettings{ZacatrusFetchMetadata: true}), http.StatusOK)
	expectError(t, fetch(3), http.StatusUnprocessableEntity, "fetch_disabled")
	if len(tried) != 0 {
		t.Errorf("BGA off: tried %v, want nothing", tried)
	}
}

func TestFetchGameImageChallengeWithoutFlareSolverr(t *testing.T) {
	orig := findImage
	findImage = func(context.Context, string, string, string) (string, error) { return "", scrape.ErrChallenge }
	t.Cleanup(func() { findImage = orig })
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	createGame(t, h, map[string]any{"name": "Catan", "link": "https://boardgamegeek.com/boardgame/1"})
	expectError(t, do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil), http.StatusServiceUnavailable, "image_fetch_unavailable")
}

func TestFetchGameImageFlareSolverrSetting(t *testing.T) {
	gotFS := stubFindImage(t)
	h := asAdmin(t, newRawHandler(t, dbtest.New(t), "http://env:8191", testAdminPassword)) // as from FLARESOLVERR_URL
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

func TestFetchGameImageBGGAPIKey(t *testing.T) {
	var gotKey string
	orig := findImage
	findImage = func(_ context.Context, _, _, bggAPIKey string) (string, error) {
		gotKey = bggAPIKey
		return testImage, nil
	}
	t.Cleanup(func() { findImage = orig })
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	createGame(t, h, map[string]any{"name": "Catan", "link": "https://boardgamegeek.com/boardgame/13"})

	for _, tt := range []struct {
		settings adminSettings
		want     string
	}{
		{adminSettings{BGGEnabled: false, BGGAPIKey: "secret"}, ""}, // a kept key is not used while disabled
		{adminSettings{BGGEnabled: true, BGGAPIKey: "secret"}, "secret"},
	} {
		expect(t, do(t, h, http.MethodPut, "/api/admin/settings", tt.settings), http.StatusOK)
		expect(t, do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil), http.StatusOK)
		if gotKey != tt.want {
			t.Errorf("enabled=%v: key = %q, want %q", tt.settings.BGGEnabled, gotKey, tt.want)
		}
	}
}

func TestFetchGameImageRejectsInvalidPicture(t *testing.T) {
	var image string
	orig := findImage
	findImage = func(context.Context, string, string, string) (string, error) { return image, nil }
	t.Cleanup(func() { findImage = orig })
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	createGame(t, h, map[string]any{"name": "Catan", "link": "https://boardgamegeek.com/boardgame/13"})

	for _, image = range []string{"https://u:p@cf.geekdo-images.com/x.jpg", "https://cf.geekdo-images.com/" + strings.Repeat("x", 500)} {
		expectError(t, do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil), http.StatusBadGateway, "image_fetch_failed")
	}
	// Nothing was stored, so the game can still be saved.
	expect(t, do(t, h, http.MethodPatch, "/api/games/1", map[string]any{"name": "Catan 2"}), http.StatusOK)
}

func TestFetchGameImageKeepsEditsMadeMeanwhile(t *testing.T) {
	h := newTestHandler(t)
	orig := findImage
	findImage = func(context.Context, string, string, string) (string, error) {
		// The user fixes the link while the old one is being fetched.
		expect(t, do(t, h, http.MethodPatch, "/api/games/1", map[string]any{"link": "https://zacatrus.es/catan.html"}), http.StatusOK)
		return testImage, nil
	}
	t.Cleanup(func() { findImage = orig })
	completeSetup(t, h, "Ana")
	createGame(t, h, map[string]any{"name": "Catan", "link": "https://boardgamegeek.com/boardgame/13"})

	expectError(t, do(t, h, http.MethodPost, "/api/games/1/fetch-image", nil), http.StatusConflict, "game_changed")
	if g := decode[gameJSON](t, do(t, h, http.MethodGet, "/api/games/1", nil)); g.Image != nil {
		t.Errorf("image = %q, want none: it came from the old link", *g.Image)
	}
}

func TestCreateGameFetchesBGGImage(t *testing.T) {
	calls := 0
	orig := findImage
	findImage = func(_ context.Context, _, _, bggAPIKey string) (string, error) {
		calls++
		if bggAPIKey != "secret" {
			t.Errorf("key = %q, want secret", bggAPIKey)
		}
		return testImage, nil
	}
	t.Cleanup(func() { findImage = orig })
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	bgg := "https://boardgamegeek.com/boardgame/13"

	// Disabled, or enabled without a key: nothing is fetched.
	for i, settings := range []adminSettings{{BGGEnabled: false, BGGAPIKey: "secret"}, {BGGEnabled: true}} {
		expect(t, do(t, h, http.MethodPut, "/api/admin/settings", settings), http.StatusOK)
		if g := createGame(t, h, map[string]any{"name": "Off " + string(rune('A'+i)), "link": bgg}); g.Image != nil {
			t.Errorf("%+v: image = %q, want none", settings, *g.Image)
		}
	}
	if calls != 0 {
		t.Fatalf("fetched %d times while the API was off", calls)
	}

	expect(t, do(t, h, http.MethodPut, "/api/admin/settings", adminSettings{BGGEnabled: true, BGGAPIKey: "secret"}), http.StatusOK)
	g := createGame(t, h, map[string]any{"name": "Catan", "link": bgg})
	if g.Image == nil || *g.Image != testImage {
		t.Errorf("image = %v, want %q", g.Image, testImage)
	}
	if g := decode[gameJSON](t, do(t, h, http.MethodGet, "/api/games/"+strconv.FormatInt(g.ID, 10), nil)); g.Image == nil {
		t.Error("image was not stored")
	}
	// Not fetched: a typed-in picture, a non-BGG site, a BGG page that is not a game.
	createGame(t, h, map[string]any{"name": "Typed", "link": bgg, "image": "https://example.com/a.jpg"})
	createGame(t, h, map[string]any{"name": "Azul", "link": "https://zacatrus.es/azul.html"})
	createGame(t, h, map[string]any{"name": "Version", "link": "https://boardgamegeek.com/boardgameversion/1"})
	if calls != 1 {
		t.Errorf("fetched %d times, want 1", calls)
	}
}

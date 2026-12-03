package api

import (
	"fmt"
	"net/http"
	"testing"
)

func ratingPathFor(gameID, memberID int64) string {
	return fmt.Sprintf("/api/games/%d/ratings/%d", gameID, memberID)
}

func rate(t *testing.T, h http.Handler, gameID, memberID int64, stars any) gameRatingsJSON {
	t.Helper()
	rec := do(t, h, http.MethodPut, ratingPathFor(gameID, memberID), map[string]any{"stars": stars})
	expect(t, rec, http.StatusOK)
	return decode[gameRatingsJSON](t, rec)
}

func raters(r gameRatingsJSON) string {
	out := make([]string, len(r.Members))
	for i, m := range r.Members {
		stars := "-"
		if m.Stars != nil {
			stars = fmt.Sprint(*m.Stars)
		}
		out[i] = fmt.Sprintf("%s:%d:%s:%v", m.Name, m.Plays, stars, m.CanRate)
	}
	return fmt.Sprint(out)
}

func TestRatingsRequirePlay(t *testing.T) {
	f := newSessionFixture(t)

	// R5: no session yet.
	expectError(t, do(t, f.h, http.MethodPut, ratingPathFor(f.catan.ID, f.ana.ID), map[string]any{"stars": 4}),
		http.StatusConflict, "rating_requires_play")

	f.mustCreate(t, f.catan.ID, "2026-11-01", f.ana.ID)
	f.mustCreate(t, f.catan.ID, "2026-11-02", f.ana.ID)
	r := rate(t, f.h, f.catan.ID, f.ana.ID, 4)
	if r.RatingCount != 1 || r.AvgRating == nil || *r.AvgRating != 4 {
		t.Errorf("summary = %v avg over %d, want 4 over 1", r.AvgRating, r.RatingCount)
	}

	// Luis has not played Catan.
	expectError(t, do(t, f.h, http.MethodPut, ratingPathFor(f.catan.ID, f.luis.ID), map[string]any{"stars": 2}),
		http.StatusConflict, "rating_requires_play")
	// Ana has not played Azul.
	expectError(t, do(t, f.h, http.MethodPut, ratingPathFor(f.azul.ID, f.ana.ID), map[string]any{"stars": 2}),
		http.StatusConflict, "rating_requires_play")

	if got, want := raters(r), "[Ana:2:4:true]"; got != want {
		t.Errorf("members = %s, want %s", got, want)
	}
}

func TestRatingUpsertAndAverage(t *testing.T) {
	f := newSessionFixture(t)
	f.mustCreate(t, f.catan.ID, "2026-11-01", f.ana.ID, f.luis.ID)

	rate(t, f.h, f.catan.ID, f.ana.ID, 5)
	r := rate(t, f.h, f.catan.ID, f.luis.ID, 2)
	if *r.AvgRating != 3.5 || r.RatingCount != 2 {
		t.Errorf("avg = %v over %d, want 3.5 over 2", *r.AvgRating, r.RatingCount)
	}

	// R6: rating again overwrites; still one rating per member.
	r = rate(t, f.h, f.catan.ID, f.luis.ID, 3)
	if *r.AvgRating != 4 || r.RatingCount != 2 || raters(r) != "[Ana:1:5:true Luis:1:3:true]" {
		t.Errorf("after re-rating: avg %v over %d, members %s", *r.AvgRating, r.RatingCount, raters(r))
	}

	g := decode[gameJSON](t, do(t, f.h, http.MethodGet, fmt.Sprintf("/api/games/%d", f.catan.ID), nil))
	if g.AvgRating == nil || *g.AvgRating != 4 || g.RatingCount != 2 {
		t.Errorf("game avg = %v over %d", g.AvgRating, g.RatingCount)
	}

	// Members who played but have not rated are listed with no stars.
	f.mustCreate(t, f.azul.ID, "2026-11-03", f.luis.ID)
	rec := do(t, f.h, http.MethodGet, fmt.Sprintf("/api/games/%d/ratings", f.azul.ID), nil)
	expect(t, rec, http.StatusOK)
	r = decode[gameRatingsJSON](t, rec)
	if r.AvgRating != nil || r.RatingCount != 0 || raters(r) != "[Luis:1:-:true]" {
		t.Errorf("unrated game: avg %v over %d, members %s", r.AvgRating, r.RatingCount, raters(r))
	}
}

func TestRatingValidation(t *testing.T) {
	f := newSessionFixture(t)
	f.mustCreate(t, f.catan.ID, "2026-11-01", f.ana.ID)
	path := ratingPathFor(f.catan.ID, f.ana.ID)

	for name, body := range map[string]any{
		"zero":    map[string]any{"stars": 0},
		"six":     map[string]any{"stars": 6},
		"missing": map[string]any{},
		"null":    `{"stars": null}`,
	} {
		t.Run(name, func(t *testing.T) {
			expectError(t, do(t, f.h, http.MethodPut, path, body), http.StatusBadRequest, "validation_failed")
		})
	}
	expectError(t, do(t, f.h, http.MethodPut, path, map[string]any{"stars": 2.5}), http.StatusBadRequest, "invalid_json")

	expectError(t, do(t, f.h, http.MethodPut, ratingPathFor(999, f.ana.ID), map[string]any{"stars": 3}), http.StatusNotFound, "game_not_found")
	expectError(t, do(t, f.h, http.MethodPut, ratingPathFor(f.catan.ID, 999), map[string]any{"stars": 3}), http.StatusNotFound, "member_not_found")
	expectError(t, do(t, f.h, http.MethodPut, "/api/games/1/ratings/abc", map[string]any{"stars": 3}), http.StatusNotFound, "member_not_found")
	expectError(t, do(t, f.h, http.MethodGet, "/api/games/999/ratings", nil), http.StatusNotFound, "game_not_found")
}

func TestRatingKeptAfterSessionDeleted(t *testing.T) {
	f := newSessionFixture(t)
	s := f.mustCreate(t, f.catan.ID, "2026-11-01", f.ana.ID)
	rate(t, f.h, f.catan.ID, f.ana.ID, 4)

	expect(t, do(t, f.h, http.MethodDelete, fmt.Sprintf("/api/sessions/%d", s.ID), nil), http.StatusNoContent)

	// R7: the rating stays and still counts, but cannot be changed until Ana plays again.
	r := decode[gameRatingsJSON](t, do(t, f.h, http.MethodGet, fmt.Sprintf("/api/games/%d/ratings", f.catan.ID), nil))
	if raters(r) != "[Ana:0:4:false]" || r.RatingCount != 1 {
		t.Errorf("members = %s, count %d", raters(r), r.RatingCount)
	}
	expectError(t, do(t, f.h, http.MethodPut, ratingPathFor(f.catan.ID, f.ana.ID), map[string]any{"stars": 5}),
		http.StatusConflict, "rating_requires_play")

	// It can still be removed.
	rec := do(t, f.h, http.MethodDelete, ratingPathFor(f.catan.ID, f.ana.ID), nil)
	expect(t, rec, http.StatusOK)
	if r := decode[gameRatingsJSON](t, rec); len(r.Members) != 0 || r.AvgRating != nil {
		t.Errorf("after delete: %s avg %v", raters(r), r.AvgRating)
	}
	expectError(t, do(t, f.h, http.MethodDelete, ratingPathFor(f.catan.ID, f.ana.ID), nil), http.StatusNotFound, "rating_not_found")
}

func TestArchivedMemberCanRatePlayedGame(t *testing.T) {
	f := newSessionFixture(t)
	f.mustCreate(t, f.catan.ID, "2026-11-01", f.luis.ID)
	expect(t, do(t, f.h, http.MethodPatch, fmt.Sprintf("/api/members/%d", f.luis.ID), map[string]any{"archived": true}), http.StatusOK)

	r := rate(t, f.h, f.catan.ID, f.luis.ID, 3)
	if len(r.Members) != 1 || !r.Members[0].Archived || *r.Members[0].Stars != 3 {
		t.Errorf("members = %+v", r.Members)
	}
}

func TestGamesSortByRating(t *testing.T) {
	f := newSessionFixture(t)
	hanabi := createGame(t, f.h, map[string]any{"name": "Hanabi"})
	for _, g := range []int64{f.catan.ID, f.azul.ID} {
		f.mustCreate(t, g, "2026-11-01", f.ana.ID, f.luis.ID)
	}
	rate(t, f.h, f.catan.ID, f.ana.ID, 5)
	rate(t, f.h, f.catan.ID, f.luis.ID, 4) // 4.5
	rate(t, f.h, f.azul.ID, f.ana.ID, 2)   // 2

	rec := do(t, f.h, http.MethodGet, "/api/games?sort=rating&order=desc", nil)
	expect(t, rec, http.StatusOK)
	games := decode[[]gameJSON](t, rec)
	if got := fmt.Sprint(games[0].Name, " ", games[1].Name, " ", games[2].Name); got != "Catan Azul Hanabi" {
		t.Errorf("order = %s, want Catan Azul Hanabi (unrated last)", got)
	}
	if *games[0].AvgRating != 4.5 || games[0].RatingCount != 2 || games[2].AvgRating != nil || games[2].ID != hanabi.ID {
		t.Errorf("games = %+v", games)
	}
	if got := fmt.Sprint(listGames(t, f.h, "?sort=rating")); got != "[Azul Catan Hanabi]" {
		t.Errorf("ascending = %s, want unrated last", got)
	}

	// Ties break by name A→Z in both directions, including among unrated games.
	createGame(t, f.h, map[string]any{"name": "Agricola"})
	if got := fmt.Sprint(listGames(t, f.h, "?sort=rating&order=desc")); got != "[Catan Azul Agricola Hanabi]" {
		t.Errorf("descending with unrated ties = %s", got)
	}
}

func TestRatingWritesRequireSetup(t *testing.T) {
	h := newTestHandler(t)
	expectError(t, do(t, h, http.MethodPut, "/api/games/1/ratings/1", map[string]any{"stars": 3}), http.StatusConflict, "setup_required")
	expectError(t, do(t, h, http.MethodDelete, "/api/games/1/ratings/1", nil), http.StatusConflict, "setup_required")
}

func TestRatingTriggerMapsToConflict(t *testing.T) {
	// The API checks R5 first; if a write still reaches the trigger, it maps to the same error.
	_, conn := newTestEnv(t)
	if _, err := conn.Exec(`INSERT INTO members (id, name) VALUES (1, 'Ana')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO games (id, name) VALUES (1, 'Catan')`); err != nil {
		t.Fatal(err)
	}
	_, err := conn.Exec(`INSERT INTO ratings (member_id, game_id, stars) VALUES (1, 1, 3)`)
	if !isRatingTrigger(err) {
		t.Errorf("isRatingTrigger(%v) = false, want true", err)
	}
}

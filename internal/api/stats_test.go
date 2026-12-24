package api

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func getStats(t *testing.T, h http.Handler) statsJSON {
	t.Helper()
	rec := do(t, h, http.MethodGet, "/api/stats", nil)
	expect(t, rec, http.StatusOK)
	return decode[statsJSON](t, rec)
}

func gameNames(gs []gameJSON) string {
	out := make([]string, len(gs))
	for i, g := range gs {
		out[i] = g.Name
	}
	return fmt.Sprint(out)
}

func TestStatsEmpty(t *testing.T) {
	st := getStats(t, newTestHandler(t))
	if st.Sessions != 0 || st.TotalMinutes != 0 || st.ActiveGames != 0 ||
		st.MostPlayed == nil || st.LeastRecentlyPlayed == nil {
		t.Errorf("empty stats = %+v, want zeros and empty (non-null) lists", st)
	}
}

func TestStats(t *testing.T) {
	f := newSessionFixture(t) // members Ana, Luis; games Catan, Azul
	hanabi := createGame(t, f.h, map[string]any{"name": "Hanabi"})
	old := createGame(t, f.h, map[string]any{"name": "Monopoly"})
	createGame(t, f.h, map[string]any{"name": "Dixit"}) // never played

	f.mustCreate(t, f.catan.ID, "2026-10-01", f.ana.ID, f.luis.ID) // 60 min each
	f.mustCreate(t, f.catan.ID, "2026-11-01", f.ana.ID)
	f.mustCreate(t, f.azul.ID, "2026-11-20", f.ana.ID)
	f.mustCreate(t, hanabi.ID, "2026-09-01", f.luis.ID)
	f.mustCreate(t, old.ID, "2026-01-01", f.ana.ID)
	expect(t, do(t, f.h, http.MethodPatch, fmt.Sprintf("/api/games/%d", old.ID), map[string]any{"archived": true}), http.StatusOK)

	st := getStats(t, f.h)

	// Totals include the archived game's session; lists only active games.
	if st.Sessions != 5 || st.TotalMinutes != 300 || st.ActiveGames != 4 {
		t.Errorf("totals = %d sessions, %d min, %d games; want 5, 300, 4", st.Sessions, st.TotalMinutes, st.ActiveGames)
	}
	for _, c := range []struct{ name, got, want string }{
		{"most played", gameNames(st.MostPlayed), "[Catan Azul Hanabi]"},
		{"least recently played", gameNames(st.LeastRecentlyPlayed), "[Dixit Hanabi Catan Azul]"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %s, want %s", c.name, c.got, c.want)
		}
	}
}

// The game lists stop at 5.
func TestStatsLimits(t *testing.T) {
	f := newSessionFixture(t)
	for i := range 6 {
		g := createGame(t, f.h, map[string]any{"name": fmt.Sprintf("Game %d", i)})
		f.mustCreate(t, g.ID, "2026-11-01", f.ana.ID)
	}

	st := getStats(t, f.h)
	if len(st.MostPlayed) != 5 || len(st.LeastRecentlyPlayed) != 5 {
		t.Errorf("list lengths = %d, %d; want 5 each", len(st.MostPlayed), len(st.LeastRecentlyPlayed))
	}
}

// R13: a scheduled session (future date) is listed but counts nowhere until its day comes.
func TestScheduledSessionsDoNotCount(t *testing.T) {
	f := newSessionFixture(t)
	f.mustCreate(t, f.catan.ID, "2026-11-01", f.ana.ID)
	future := time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly)
	f.mustCreate(t, f.azul.ID, future, f.ana.ID)

	if st := getStats(t, f.h); st.Sessions != 1 || gameNames(st.MostPlayed) != "[Catan]" {
		t.Errorf("stats = %d sessions, most played %s; want 1, [Catan]", st.Sessions, gameNames(st.MostPlayed))
	}
	azul := decode[gameJSON](t, do(t, f.h, http.MethodGet, fmt.Sprintf("/api/games/%d", f.azul.ID), nil))
	if azul.SessionCount != 0 || azul.LastPlayedOn != nil {
		t.Errorf("azul = %d sessions, last played %v; want unplayed", azul.SessionCount, azul.LastPlayedOn)
	}
	expectError(t, do(t, f.h, http.MethodPut, ratingPathFor(f.azul.ID, f.ana.ID), map[string]any{"stars": 4}),
		http.StatusConflict, "rating_requires_play")
	if got := decode[[]sessionJSON](t, do(t, f.h, http.MethodGet, "/api/sessions", nil)); len(got) != 2 {
		t.Errorf("sessions listed = %d, want both", len(got))
	}
}

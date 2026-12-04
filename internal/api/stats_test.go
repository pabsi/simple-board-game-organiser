package api

import (
	"fmt"
	"net/http"
	"testing"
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
		st.MostPlayed == nil || st.TopRated == nil || st.LeastRecentlyPlayed == nil || st.MemberFavorites == nil {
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
	rate(t, f.h, f.catan.ID, f.ana.ID, 3)
	rate(t, f.h, f.catan.ID, f.luis.ID, 5) // Catan 4.0
	rate(t, f.h, f.azul.ID, f.ana.ID, 5)   // Azul 5.0
	rate(t, f.h, hanabi.ID, f.luis.ID, 4)  // Hanabi 4.0 (1 rating)
	rate(t, f.h, old.ID, f.ana.ID, 5)
	expect(t, do(t, f.h, http.MethodPatch, fmt.Sprintf("/api/games/%d", old.ID), map[string]any{"archived": true}), http.StatusOK)

	st := getStats(t, f.h)

	// Totals include the archived game's session; lists only active games.
	if st.Sessions != 5 || st.TotalMinutes != 300 || st.ActiveGames != 4 {
		t.Errorf("totals = %d sessions, %d min, %d games; want 5, 300, 4", st.Sessions, st.TotalMinutes, st.ActiveGames)
	}
	for _, c := range []struct{ name, got, want string }{
		{"most played", gameNames(st.MostPlayed), "[Catan Azul Hanabi]"},
		// Equal averages: more ratings first.
		{"top rated", gameNames(st.TopRated), "[Azul Catan Hanabi]"},
		{"least recently played", gameNames(st.LeastRecentlyPlayed), "[Dixit Hanabi Catan Azul]"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %s, want %s", c.name, c.got, c.want)
		}
	}

	// Favourites: 4-5 stars on active games only, best first (Ana's 3-star Catan is not one).
	fav := map[string]string{}
	for _, m := range st.MemberFavorites {
		var gs []string
		for _, g := range m.Games {
			gs = append(gs, fmt.Sprintf("%s:%d", g.Name, g.Stars))
		}
		fav[m.Name] = fmt.Sprint(gs)
	}
	if fav["Ana"] != "[Azul:5]" || fav["Luis"] != "[Catan:5 Hanabi:4]" || len(fav) != 2 {
		t.Errorf("favourites = %v", fav)
	}
}

// The game lists stop at 5 and favourites at 3 per member.
func TestStatsLimits(t *testing.T) {
	f := newSessionFixture(t)
	for i := range 6 {
		g := createGame(t, f.h, map[string]any{"name": fmt.Sprintf("Game %d", i)})
		f.mustCreate(t, g.ID, "2026-11-01", f.ana.ID)
		rate(t, f.h, g.ID, f.ana.ID, 4+int64(i%2))
	}

	st := getStats(t, f.h)
	if len(st.MostPlayed) != 5 || len(st.TopRated) != 5 || len(st.LeastRecentlyPlayed) != 5 {
		t.Errorf("list lengths = %d, %d, %d; want 5 each", len(st.MostPlayed), len(st.TopRated), len(st.LeastRecentlyPlayed))
	}
	// Luis has no favourites, so only Ana is listed.
	if len(st.MemberFavorites) != 1 || st.MemberFavorites[0].Name != "Ana" || len(st.MemberFavorites[0].Games) != 3 {
		t.Errorf("favourites = %+v, want only Ana with 3 games", st.MemberFavorites)
	}
}

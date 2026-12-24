package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func winnerNames(s sessionJSON) string {
	var names []string
	for _, p := range s.Players {
		if p.Won {
			names = append(names, p.Name)
		}
	}
	return fmt.Sprint(names)
}

func TestSessionWinners(t *testing.T) {
	f := newSessionFixture(t)
	body := func(members, winners []int64) map[string]any {
		return map[string]any{"game_id": f.catan.ID, "played_on": "2026-11-30", "duration_minutes": 60, "member_ids": members, "winner_ids": winners}
	}

	// R12: winners are optional and can be several.
	rec := f.create(t, body([]int64{f.ana.ID, f.luis.ID}, []int64{f.luis.ID, f.ana.ID, f.ana.ID}))
	expect(t, rec, http.StatusCreated)
	s := decode[sessionJSON](t, rec)
	if winnerNames(s) != "[Ana Luis]" {
		t.Errorf("winners = %s, want [Ana Luis]", winnerNames(s))
	}
	if none := f.mustCreate(t, f.azul.ID, "2026-11-30", f.ana.ID); winnerNames(none) != "[]" {
		t.Errorf("winners = %s, want none", winnerNames(none))
	}

	// A winner must be one of the session's players.
	e := expectError(t, f.create(t, body([]int64{f.ana.ID}, []int64{f.luis.ID})), http.StatusBadRequest, "validation_failed")
	if e.Fields["winner_ids"] != "not_player" {
		t.Errorf("fields = %v", e.Fields)
	}

	path := fmt.Sprintf("/api/sessions/%d", s.ID)
	patch := func(b map[string]any) sessionJSON {
		t.Helper()
		rec := do(t, f.h, http.MethodPatch, path, b)
		expect(t, rec, http.StatusOK)
		return decode[sessionJSON](t, rec)
	}
	// Absent winner_ids keeps the winners; dropping a player drops them as winner.
	if u := patch(map[string]any{"notes": "x"}); winnerNames(u) != "[Ana Luis]" {
		t.Errorf("after notes edit: winners = %s", winnerNames(u))
	}
	if u := patch(map[string]any{"member_ids": []int64{f.ana.ID}}); winnerNames(u) != "[Ana]" {
		t.Errorf("after removing Luis: winners = %s", winnerNames(u))
	}
	if u := patch(map[string]any{"winner_ids": []int64{}}); winnerNames(u) != "[]" {
		t.Errorf("after clearing: winners = %s", winnerNames(u))
	}

	// Winners come first, then the rest, each by name: in one session and in the list.
	rec = f.create(t, body([]int64{f.ana.ID, f.luis.ID}, []int64{f.luis.ID}))
	expect(t, rec, http.StatusCreated)
	if got := playerNames(decode[sessionJSON](t, rec)); got != "[Luis Ana]" {
		t.Errorf("players = %s, want [Luis Ana]", got)
	}
	rec = do(t, f.h, http.MethodGet, "/api/sessions", nil)
	expect(t, rec, http.StatusOK)
	if got := playerNames(decode[[]sessionJSON](t, rec)[0]); got != "[Luis Ana]" {
		t.Errorf("listed players = %s, want [Luis Ana]", got)
	}
}

func TestScoreboard(t *testing.T) {
	f := newSessionFixture(t)
	eva := decode[memberJSON](t, do(t, f.h, http.MethodPost, "/api/members", map[string]any{"name": "Eva"}))
	bea := decode[memberJSON](t, do(t, f.h, http.MethodPost, "/api/members", map[string]any{"name": "Bea"}))
	play := func(game int64, members, winners []int64) {
		t.Helper()
		expect(t, f.create(t, map[string]any{
			"game_id": game, "played_on": "2026-11-30", "duration_minutes": 60, "member_ids": members, "winner_ids": winners,
		}), http.StatusCreated)
	}
	play(f.catan.ID, []int64{f.ana.ID, f.luis.ID}, []int64{f.ana.ID})
	play(f.azul.ID, []int64{f.ana.ID, f.luis.ID, bea.ID}, []int64{f.luis.ID})
	play(f.catan.ID, []int64{f.luis.ID, eva.ID}, []int64{f.luis.ID, eva.ID})       // shared win
	play(f.azul.ID, []int64{f.ana.ID, f.luis.ID, eva.ID}, nil)                     // no winner: not counted
	play(f.azul.ID, []int64{f.ana.ID, f.luis.ID, eva.ID, bea.ID}, []int64{eva.ID}) // Eva: Azul ties Catan

	rec := do(t, f.h, http.MethodGet, "/api/scoreboard", nil)
	expect(t, rec, http.StatusOK)
	var got []string
	for _, s := range decode[[]scoreJSON](t, rec) {
		var tops []string
		for _, g := range s.TopGames {
			tops = append(tops, g.Name)
		}
		got = append(got, fmt.Sprintf("%s %d/%d %v", s.Name, s.Wins, s.Plays, tops))
	}
	// Eva and Luis 2 wins, Eva first on win rate (2/2 vs 2/4); Ana 1 win; Bea none.
	// Most wins at: ties list every game, by name.
	if want := "[Eva 2/2 [Azul Catan] Luis 2/4 [Azul Catan] Ana 1/3 [Catan] Bea 0/2 []]"; fmt.Sprint(got) != want {
		t.Errorf("scoreboard = %v, want %s", got, want)
	}
	if body := do(t, f.h, http.MethodGet, "/api/scoreboard", nil).Body.String(); !strings.Contains(body, `"name":"Bea","color":null,"archived":false,"wins":0,"plays":2,"top_games":[]`) {
		t.Errorf("a member with no wins should have top_games [], got %s", body)
	}
}

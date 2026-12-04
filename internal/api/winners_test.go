package api

import (
	"fmt"
	"net/http"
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
}

func TestScoreboard(t *testing.T) {
	f := newSessionFixture(t)
	eva := decode[memberJSON](t, do(t, f.h, http.MethodPost, "/api/members", map[string]any{"name": "Eva"}))
	play := func(members, winners []int64) {
		t.Helper()
		expect(t, f.create(t, map[string]any{
			"game_id": f.catan.ID, "played_on": "2026-11-30", "duration_minutes": 60, "member_ids": members, "winner_ids": winners,
		}), http.StatusCreated)
	}
	play([]int64{f.ana.ID, f.luis.ID}, []int64{f.ana.ID})
	play([]int64{f.ana.ID, f.luis.ID}, []int64{f.luis.ID})
	play([]int64{f.luis.ID, eva.ID}, []int64{f.luis.ID, eva.ID}) // shared win
	play([]int64{f.ana.ID, f.luis.ID, eva.ID}, nil)              // no winner: not counted

	rec := do(t, f.h, http.MethodGet, "/api/scoreboard", nil)
	expect(t, rec, http.StatusOK)
	var got []string
	for _, s := range decode[[]scoreJSON](t, rec) {
		got = append(got, fmt.Sprintf("%s %d/%d", s.Name, s.Wins, s.Plays))
	}
	// Luis 2 wins; Eva and Ana 1 win each, Eva first on win rate (1/1 vs 1/2).
	if want := "[Luis 2/3 Eva 1/1 Ana 1/2]"; fmt.Sprint(got) != want {
		t.Errorf("scoreboard = %v, want %s", got, want)
	}
}

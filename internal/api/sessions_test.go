package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type sessionFixture struct {
	h           http.Handler
	ana, luis   memberJSON
	catan, azul gameJSON
}

func newSessionFixture(t *testing.T) sessionFixture {
	t.Helper()
	h := newTestHandler(t)
	ms := completeSetup(t, h, "Ana", "Luis")
	return sessionFixture{
		h:     h,
		ana:   ms[0],
		luis:  ms[1],
		catan: createGame(t, h, map[string]any{"name": "Catan", "est_minutes": 90}),
		azul:  createGame(t, h, map[string]any{"name": "Azul"}),
	}
}

func (f sessionFixture) create(t *testing.T, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return do(t, f.h, http.MethodPost, "/api/sessions", body)
}

func (f sessionFixture) mustCreate(t *testing.T, gameID int64, playedOn string, members ...int64) sessionJSON {
	t.Helper()
	rec := f.create(t, map[string]any{"game_id": gameID, "played_on": playedOn, "duration_minutes": 60, "member_ids": members})
	expect(t, rec, http.StatusCreated)
	return decode[sessionJSON](t, rec)
}

func playerNames(s sessionJSON) string {
	names := make([]string, len(s.Players))
	for i, p := range s.Players {
		names[i] = p.Name
	}
	return fmt.Sprint(names)
}

func TestCreateSession(t *testing.T) {
	f := newSessionFixture(t)

	rec := f.create(t, map[string]any{
		"game_id": f.catan.ID, "played_on": "2026-11-30", "duration_minutes": 95,
		"notes": " Close game ", "member_ids": []int64{f.luis.ID, f.ana.ID, f.ana.ID},
	})
	expect(t, rec, http.StatusCreated)
	s := decode[sessionJSON](t, rec)
	if s.ID == 0 || s.GameID != f.catan.ID || s.GameName != "Catan" || s.PlayedOn != "2026-11-30" ||
		s.DurationMinutes != 95 || *s.Notes != "Close game" || playerNames(s) != "[Ana Luis]" {
		t.Errorf("created = %+v (players %s)", s, playerNames(s))
	}

	got := decode[sessionJSON](t, do(t, f.h, http.MethodGet, fmt.Sprintf("/api/sessions/%d", s.ID), nil))
	if got.ID != s.ID || playerNames(got) != "[Ana Luis]" {
		t.Errorf("GET = %+v", got)
	}

	g := decode[gameJSON](t, do(t, f.h, http.MethodGet, fmt.Sprintf("/api/games/%d", f.catan.ID), nil))
	if g.SessionCount != 1 || g.LastPlayedOn == nil || *g.LastPlayedOn != "2026-11-30" {
		t.Errorf("game stats = %d sessions, last played %v", g.SessionCount, g.LastPlayedOn)
	}
}

func TestSessionValidation(t *testing.T) {
	f := newSessionFixture(t)
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	farFuture := time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly) // the first day counted as scheduled

	valid := func(override map[string]any) map[string]any {
		body := map[string]any{"game_id": f.catan.ID, "played_on": "2026-11-30", "duration_minutes": 60, "member_ids": []int64{f.ana.ID}}
		for k, v := range override {
			if v == nil {
				delete(body, k)
			} else {
				body[k] = v
			}
		}
		return body
	}

	tests := []struct {
		name  string
		body  map[string]any
		field string
		code  string
	}{
		{"no players (R4)", valid(map[string]any{"member_ids": []int64{}}), "member_ids", "required"},
		{"players missing (R4)", valid(map[string]any{"member_ids": nil}), "member_ids", "required"},
		{"unknown player", valid(map[string]any{"member_ids": []int64{999}}), "member_ids", "not_found"},
		{"game missing", valid(map[string]any{"game_id": nil}), "game_id", "required"},
		{"unknown game", valid(map[string]any{"game_id": 999}), "game_id", "not_found"},
		{"date missing", valid(map[string]any{"played_on": nil}), "played_on", "required"},
		{"date malformed", valid(map[string]any{"played_on": "30/11/2026"}), "played_on", "invalid"},
		{"date impossible", valid(map[string]any{"played_on": "2026-02-30"}), "played_on", "invalid"},
		{"winners of a scheduled session (R13)", valid(map[string]any{"played_on": farFuture, "winner_ids": []int64{f.ana.ID}}), "winner_ids", "scheduled"},
		{"duration missing", valid(map[string]any{"duration_minutes": nil}), "duration_minutes", "out_of_range"},
		{"duration too long", valid(map[string]any{"duration_minutes": 1441}), "duration_minutes", "out_of_range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := expectError(t, f.create(t, tt.body), http.StatusBadRequest, "validation_failed")
			if e.Fields[tt.field] != tt.code {
				t.Errorf("fields = %v, want %s: %s", e.Fields, tt.field, tt.code)
			}
		})
	}

	// R13: a future date schedules the session. Winners tomorrow are accepted:
	// the browser's local date may be ahead of the server's UTC date.
	expect(t, f.create(t, valid(map[string]any{"played_on": farFuture})), http.StatusCreated)
	expect(t, f.create(t, valid(map[string]any{"played_on": tomorrow, "winner_ids": []int64{f.ana.ID}})), http.StatusCreated)

	if got := decode[[]sessionJSON](t, do(t, f.h, http.MethodGet, "/api/sessions", nil)); len(got) != 2 {
		t.Errorf("sessions stored = %d, want only the 2 valid ones", len(got))
	}
}

func TestSessionsRejectArchivedGameAndMembers(t *testing.T) {
	f := newSessionFixture(t)
	s := f.mustCreate(t, f.catan.ID, "2026-11-01", f.ana.ID, f.luis.ID)

	expect(t, do(t, f.h, http.MethodPatch, fmt.Sprintf("/api/members/%d", f.luis.ID), map[string]any{"archived": true}), http.StatusOK)
	expect(t, do(t, f.h, http.MethodPatch, fmt.Sprintf("/api/games/%d", f.catan.ID), map[string]any{"archived": true}), http.StatusOK)

	// R2: archived members cannot join new sessions; archived games cannot be used for new sessions.
	e := expectError(t, f.create(t, map[string]any{"game_id": f.azul.ID, "played_on": "2026-11-30", "duration_minutes": 30, "member_ids": []int64{f.luis.ID}}),
		http.StatusBadRequest, "validation_failed")
	if e.Fields["member_ids"] != "archived" {
		t.Errorf("fields = %v, want member_ids: archived", e.Fields)
	}
	e = expectError(t, f.create(t, map[string]any{"game_id": f.catan.ID, "played_on": "2026-11-30", "duration_minutes": 30, "member_ids": []int64{f.ana.ID}}),
		http.StatusBadRequest, "validation_failed")
	if e.Fields["game_id"] != "archived" {
		t.Errorf("fields = %v, want game_id: archived", e.Fields)
	}

	// Editing an old session keeps its archived game and archived players.
	path := fmt.Sprintf("/api/sessions/%d", s.ID)
	rec := do(t, f.h, http.MethodPatch, path, map[string]any{"duration_minutes": 75})
	expect(t, rec, http.StatusOK)
	if u := decode[sessionJSON](t, rec); u.DurationMinutes != 75 || playerNames(u) != "[Ana Luis]" || !u.Players[1].Archived {
		t.Errorf("updated = %+v", u)
	}
	expect(t, do(t, f.h, http.MethodPatch, path, map[string]any{"member_ids": []int64{f.luis.ID}}), http.StatusOK)

	// ...but an archived member cannot be added to it afresh.
	s2 := f.mustCreate(t, f.azul.ID, "2026-11-02", f.ana.ID)
	e = expectError(t, do(t, f.h, http.MethodPatch, fmt.Sprintf("/api/sessions/%d", s2.ID), map[string]any{"member_ids": []int64{f.ana.ID, f.luis.ID}}),
		http.StatusBadRequest, "validation_failed")
	if e.Fields["member_ids"] != "archived" {
		t.Errorf("fields = %v, want member_ids: archived", e.Fields)
	}
}

func TestUpdateSession(t *testing.T) {
	f := newSessionFixture(t)
	s := f.mustCreate(t, f.catan.ID, "2026-11-01", f.ana.ID)
	path := fmt.Sprintf("/api/sessions/%d", s.ID)

	rec := do(t, f.h, http.MethodPatch, path, map[string]any{
		"game_id": f.azul.ID, "played_on": "2026-11-02", "notes": "rematch", "member_ids": []int64{f.ana.ID, f.luis.ID},
	})
	expect(t, rec, http.StatusOK)
	u := decode[sessionJSON](t, rec)
	if u.GameName != "Azul" || u.PlayedOn != "2026-11-02" || u.DurationMinutes != 60 || *u.Notes != "rematch" || playerNames(u) != "[Ana Luis]" {
		t.Errorf("updated = %+v", u)
	}

	u = decode[sessionJSON](t, do(t, f.h, http.MethodPatch, path, `{"notes": null}`))
	if u.Notes != nil || playerNames(u) != "[Ana Luis]" {
		t.Errorf("updated = %+v, want notes cleared and players unchanged", u)
	}

	e := expectError(t, do(t, f.h, http.MethodPatch, path, map[string]any{"member_ids": []int64{}}), http.StatusBadRequest, "validation_failed")
	if e.Fields["member_ids"] != "required" {
		t.Errorf("fields = %v", e.Fields)
	}
	expectError(t, do(t, f.h, http.MethodPatch, "/api/sessions/999", map[string]any{"notes": "x"}), http.StatusNotFound, "session_not_found")
	expectError(t, do(t, f.h, http.MethodGet, "/api/sessions/999", nil), http.StatusNotFound, "session_not_found")
}

func TestListSessionsFilters(t *testing.T) {
	f := newSessionFixture(t)
	f.mustCreate(t, f.catan.ID, "2026-10-01", f.ana.ID)
	f.mustCreate(t, f.azul.ID, "2026-11-15", f.ana.ID, f.luis.ID)
	f.mustCreate(t, f.catan.ID, "2026-11-20", f.luis.ID)

	list := func(q string) string {
		rec := do(t, f.h, http.MethodGet, "/api/sessions"+q, nil)
		expect(t, rec, http.StatusOK)
		var out []string
		for _, s := range decode[[]sessionJSON](t, rec) {
			out = append(out, s.GameName+"@"+s.PlayedOn)
		}
		return fmt.Sprint(out)
	}

	tests := []struct{ query, want string }{
		{"", "[Catan@2026-11-20 Azul@2026-11-15 Catan@2026-10-01]"},
		{fmt.Sprintf("?game_id=%d", f.catan.ID), "[Catan@2026-11-20 Catan@2026-10-01]"},
		{fmt.Sprintf("?member_id=%d", f.ana.ID), "[Azul@2026-11-15 Catan@2026-10-01]"},
		{"?from=2026-11-01", "[Catan@2026-11-20 Azul@2026-11-15]"},
		{"?from=2026-11-15&to=2026-11-15", "[Azul@2026-11-15]"},
		{fmt.Sprintf("?member_id=%d&to=2026-11-01", f.luis.ID), "[]"},
	}
	for _, tt := range tests {
		if got := list(tt.query); got != tt.want {
			t.Errorf("GET /api/sessions%s = %s, want %s", tt.query, got, tt.want)
		}
	}
	for _, q := range []string{"?game_id=abc", "?from=yesterday", "?member_id=0"} {
		expectError(t, do(t, f.h, http.MethodGet, "/api/sessions"+q, nil), http.StatusBadRequest, "validation_failed")
	}
}

func TestDeleteSessionKeepsRatings(t *testing.T) {
	h, conn := newTestEnv(t)
	ms := completeSetup(t, h, "Ana")
	game := createGame(t, h, map[string]any{"name": "Catan"})
	rec := do(t, h, http.MethodPost, "/api/sessions", map[string]any{"game_id": game.ID, "played_on": "2026-11-01", "duration_minutes": 60, "member_ids": []int64{ms[0].ID}})
	expect(t, rec, http.StatusCreated)
	s := decode[sessionJSON](t, rec)
	if _, err := conn.Exec(`INSERT INTO ratings (member_id, game_id, stars) VALUES (?, ?, 5)`, ms[0].ID, game.ID); err != nil {
		t.Fatal(err)
	}

	expect(t, do(t, h, http.MethodDelete, fmt.Sprintf("/api/sessions/%d", s.ID), nil), http.StatusNoContent)
	expectError(t, do(t, h, http.MethodDelete, fmt.Sprintf("/api/sessions/%d", s.ID), nil), http.StatusNotFound, "session_not_found")

	// R7: the rating stays after its only session is deleted.
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM ratings`).Scan(&n); err != nil || n != 1 {
		t.Errorf("ratings = %d (err %v), want 1", n, err)
	}
	// And the game can now be deleted (R3), taking the leftover rating with it.
	expect(t, do(t, h, http.MethodDelete, fmt.Sprintf("/api/games/%d", game.ID), nil), http.StatusNoContent)
}

func TestSessionWritesRequireSetup(t *testing.T) {
	h := newTestHandler(t)
	expectError(t, do(t, h, http.MethodPost, "/api/sessions", map[string]any{}), http.StatusConflict, "setup_required")
	expectError(t, do(t, h, http.MethodPatch, "/api/sessions/1", map[string]any{}), http.StatusConflict, "setup_required")
	expectError(t, do(t, h, http.MethodDelete, "/api/sessions/1", nil), http.StatusConflict, "setup_required")
}

func TestGamesSortByPlays(t *testing.T) {
	f := newSessionFixture(t)
	hanabi := createGame(t, f.h, map[string]any{"name": "Hanabi"})
	f.mustCreate(t, f.azul.ID, "2026-11-01", f.ana.ID)
	f.mustCreate(t, f.azul.ID, "2026-11-02", f.ana.ID)
	f.mustCreate(t, hanabi.ID, "2026-11-20", f.ana.ID)

	tests := []struct{ query, want string }{
		{"?sort=plays", "[Catan Hanabi Azul]"},
		{"?sort=plays&order=desc", "[Azul Hanabi Catan]"},
		// Never-played games sort last in both directions.
		{"?sort=last_played", "[Azul Hanabi Catan]"},
		{"?sort=last_played&order=desc", "[Hanabi Azul Catan]"},
	}
	for _, tt := range tests {
		if got := fmt.Sprint(listGames(t, f.h, tt.query)); got != tt.want {
			t.Errorf("GET /api/games%s = %s, want %s", tt.query, got, tt.want)
		}
	}
}

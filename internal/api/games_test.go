package api

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func createGame(t *testing.T, h http.Handler, body map[string]any) gameJSON {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/games", body)
	expect(t, rec, http.StatusCreated)
	return decode[gameJSON](t, rec)
}

func listGames(t *testing.T, h http.Handler, query string) []string {
	t.Helper()
	rec := do(t, h, http.MethodGet, "/api/games"+query, nil)
	expect(t, rec, http.StatusOK)
	games := decode[[]gameJSON](t, rec)
	out := make([]string, len(games))
	for i, g := range games {
		out[i] = g.Name
	}
	return out
}

func addSession(t *testing.T, conn *sql.DB, gameID int64) {
	t.Helper()
	if _, err := conn.Exec(`INSERT INTO sessions (game_id, played_on, duration_minutes) VALUES (?, '2026-12-01', 30)`, gameID); err != nil {
		t.Fatal(err)
	}
}

func TestCreateGame(t *testing.T) {
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")

	g := createGame(t, h, map[string]any{
		"name": "  Catan ", "labels": []string{" Strategy ", "", "Trading, strategy"}, "min_players": 3, "max_players": 4,
		"est_minutes": 90, "link": "https://boardgamegeek.com/boardgame/13/catan", "notes": "Seafarers expansion too",
	})
	if g.ID == 0 || g.Name != "Catan" || fmt.Sprint(g.Labels) != "[Strategy Trading]" || *g.MinPlayers != 3 || *g.MaxPlayers != 4 ||
		*g.EstMinutes != 90 || g.SessionCount != 0 || g.ArchivedAt != nil {
		t.Errorf("created = %+v", g)
	}

	minimal := createGame(t, h, map[string]any{"name": "Azul", "labels": []string{" "}, "notes": "  "})
	if len(minimal.Labels) != 0 || minimal.Notes != nil || minimal.MinPlayers != nil {
		t.Errorf("minimal = %+v, want empty strings stored as null and defaults", minimal)
	}

	expectError(t, do(t, h, http.MethodPost, "/api/games", map[string]any{"name": "CATAN"}), http.StatusConflict, "game_name_taken")
	expectError(t, do(t, h, http.MethodPost, "/api/games", map[string]any{"name": "X", "min_players": 2.5}), http.StatusBadRequest, "invalid_json")
	expectError(t, do(t, h, http.MethodPost, "/api/games", map[string]any{"name": "X", "year": 1995}), http.StatusBadRequest, "invalid_json")
	// Co-op and portable are labels now (migration 00009).
	expectError(t, do(t, h, http.MethodPost, "/api/games", map[string]any{"name": "X", "portable": true}), http.StatusBadRequest, "invalid_json")
}

func TestGameValidation(t *testing.T) {
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	long := func(n int) string { return strings.Repeat("a", n) }

	tests := []struct {
		name  string
		body  map[string]any
		field string
		code  string
	}{
		{"name required", map[string]any{"name": " "}, "name", "required"},
		{"name missing", map[string]any{"notes": "x"}, "name", "required"},
		{"name too long", map[string]any{"name": long(101)}, "name", "too_long"},
		{"label too long", map[string]any{"name": "X", "labels": []string{"ok", long(41)}}, "labels", "too_long"},
		{"too many labels", map[string]any{"name": "X", "labels": strings.Split("a,b,c,d,e,f,g,h,i,j,k", ",")}, "labels", "too_many"},
		{"notes too long", map[string]any{"name": "X", "notes": long(2001)}, "notes", "too_long"},
		{"min players zero (R10)", map[string]any{"name": "X", "min_players": 0}, "min_players", "out_of_range"},
		{"max players too high", map[string]any{"name": "X", "max_players": 100}, "max_players", "out_of_range"},
		{"max below min (R10)", map[string]any{"name": "X", "min_players": 4, "max_players": 2}, "max_players", "less_than_min"},
		{"duration zero (R10)", map[string]any{"name": "X", "est_minutes": 0}, "est_minutes", "out_of_range"},
		{"duration over a day", map[string]any{"name": "X", "est_minutes": 1441}, "est_minutes", "out_of_range"},
		{"link http (R9)", map[string]any{"name": "X", "link": "http://boardgamegeek.com/boardgame/13"}, "link", "invalid_https_url"},
		{"link with credentials (R9)", map[string]any{"name": "X", "link": "https://u:p@boardgamegeek.com/"}, "link", "invalid_https_url"},
		{"link not a URL (R9)", map[string]any{"name": "X", "link": "catan"}, "link", "invalid_https_url"},
		{"image http", map[string]any{"name": "X", "image": "http://example.com/a.jpg"}, "image", "invalid_https_url"},
		{"online game URL http (R9)", map[string]any{"name": "X", "online_game_url": "http://boardgamearena.com/gamepanel?game=catan"}, "online_game_url", "invalid_https_url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := expectError(t, do(t, h, http.MethodPost, "/api/games", tt.body), http.StatusBadRequest, "validation_failed")
			if e.Fields[tt.field] != tt.code {
				t.Errorf("fields = %v, want %s: %s", e.Fields, tt.field, tt.code)
			}
		})
	}

	for _, link := range []string{"https://boardgamegeek.com/boardgame/13/catan", "https://zacatrus.es/secret-number.html", "https://example.com/my-game"} {
		createGame(t, h, map[string]any{"name": link, "link": link})
	}
}

func TestGameOwner(t *testing.T) {
	h := newTestHandler(t)
	members := completeSetup(t, h, "Ana", "Bea")
	ana, bea := members[0].ID, members[1].ID

	if g := createGame(t, h, map[string]any{"name": "Mine"}); g.OwnedBy != nil {
		t.Errorf("owned_by = %v, want null by default", *g.OwnedBy)
	}
	g := createGame(t, h, map[string]any{"name": "Borrowed", "owned_by": bea})
	if g.OwnedBy == nil || *g.OwnedBy != bea {
		t.Fatalf("owned_by = %v, want %d", g.OwnedBy, bea)
	}
	e := expectError(t, do(t, h, http.MethodPost, "/api/games", map[string]any{"name": "X", "owned_by": 999}), http.StatusBadRequest, "validation_failed")
	if e.Fields["owned_by"] != "not_found" {
		t.Errorf("fields = %v, want owned_by: not_found", e.Fields)
	}

	// An archived member keeps the games they own but cannot be given new ones.
	path := fmt.Sprintf("/api/games/%d", g.ID)
	expect(t, do(t, h, http.MethodPatch, fmt.Sprintf("/api/members/%d", bea), map[string]any{"archived": true}), http.StatusOK)
	expect(t, do(t, h, http.MethodPatch, path, map[string]any{"notes": "still Bea's", "owned_by": bea}), http.StatusOK)
	e = expectError(t, do(t, h, http.MethodPost, "/api/games", map[string]any{"name": "Y", "owned_by": bea}), http.StatusBadRequest, "validation_failed")
	if e.Fields["owned_by"] != "archived" {
		t.Errorf("fields = %v, want owned_by: archived", e.Fields)
	}

	rec := do(t, h, http.MethodPatch, path, map[string]any{"owned_by": ana})
	expect(t, rec, http.StatusOK)
	if g := decode[gameJSON](t, rec); g.OwnedBy == nil || *g.OwnedBy != ana {
		t.Errorf("owned_by = %v, want %d", g.OwnedBy, ana)
	}
	rec = do(t, h, http.MethodPatch, path, map[string]any{"owned_by": nil})
	expect(t, rec, http.StatusOK)
	if g := decode[gameJSON](t, rec); g.OwnedBy != nil {
		t.Errorf("owned_by = %v, want null after clearing", *g.OwnedBy)
	}
}

func TestGameLabels(t *testing.T) {
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")

	createGame(t, h, map[string]any{"name": "Dominion", "labels": []string{"Deck building", "Card game"}})
	// R8: a label in a different case reuses the existing spelling.
	g := createGame(t, h, map[string]any{"name": "Clank!", "labels": []string{"deck BUILDING", "Adventure"}})
	if fmt.Sprint(g.Labels) != "[Deck building Adventure]" {
		t.Errorf("labels = %v, want existing spelling of Deck building", g.Labels)
	}
	createGame(t, h, map[string]any{"name": "Gloomhaven", "labels": []string{"Dungeon crawler"}})
	createGame(t, h, map[string]any{"name": "Uno", "labels": []string{"Casual", "Card game"}})

	got := func(q string) string {
		rec := do(t, h, http.MethodGet, "/api/game-labels"+q, nil)
		expect(t, rec, http.StatusOK)
		return fmt.Sprint(decode[[]string](t, rec))
	}
	if g := got(""); g != "[Adventure Card game Casual Deck building Dungeon crawler]" {
		t.Errorf("all labels = %s", g)
	}
	if g := got("?q=D"); g != "[Adventure Card game Deck building Dungeon crawler]" {
		t.Errorf("labels matching D = %s", g)
	}
	if g := got("?q=build"); g != "[Deck building]" {
		t.Errorf("labels matching build = %s", g)
	}

	// Changing the case of a game's own label is allowed when no other game uses it.
	uno := fmt.Sprintf("/api/games/%d", 4)
	rec := do(t, h, http.MethodPatch, uno, map[string]any{"labels": []string{"CASUAL", "card game"}})
	expect(t, rec, http.StatusOK)
	if g := decode[gameJSON](t, rec); fmt.Sprint(g.Labels) != "[CASUAL Card game]" {
		t.Errorf("labels = %v, want [CASUAL Card game]", g.Labels)
	}
}

func TestListGamesFiltersAndSorts(t *testing.T) {
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")

	createGame(t, h, map[string]any{"name": "Zombicide", "labels": []string{"Co-op", "Zombies"}, "max_players": 6, "est_minutes": 120})
	createGame(t, h, map[string]any{"name": "Árbol", "labels": []string{"Casual"}, "max_players": 4})
	createGame(t, h, map[string]any{"name": "azul", "labels": []string{"Abstract"}, "max_players": 4, "est_minutes": 45})
	createGame(t, h, map[string]any{"name": "Hanabi", "labels": []string{"Casual", "Co-op"}, "max_players": 5, "est_minutes": 25})
	old := createGame(t, h, map[string]any{"name": "Monopoly", "archived": true})
	if old.ArchivedAt == nil {
		t.Fatal("game created with archived: true is not archived")
	}

	tests := []struct{ query, want string }{
		// Default: active games by name; accents and case collate naturally.
		{"", "[Árbol azul Hanabi Zombicide]"},
		{"?order=desc", "[Zombicide Hanabi azul Árbol]"},
		{"?archived=true", "[Monopoly]"},
		{"?archived=all", "[Árbol azul Hanabi Monopoly Zombicide]"},
		{"?q=AN", "[Hanabi]"},
		{"?label=casual", "[Árbol Hanabi]"},
		{"?label=co-op&label=CASUAL", "[Hanabi]"}, // all labels must match
		{"?label=co", "[]"},                       // whole labels only
		// Unset values sort last in both directions; ties break by name.
		{"?sort=duration", "[Hanabi azul Zombicide Árbol]"},
		{"?sort=duration&order=desc", "[Zombicide azul Hanabi Árbol]"},
		{"?sort=players&order=desc", "[Zombicide Hanabi Árbol azul]"}, // ties (4 players) stay A→Z
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			if got := fmt.Sprint(listGames(t, h, tt.query)); got != tt.want {
				t.Errorf("GET /api/games%s = %s, want %s", tt.query, got, tt.want)
			}
		})
	}

	// year and created: games no longer have them (migrations 00004 and 00007).
	for _, q := range []string{"?sort=popularity", "?sort=year", "?sort=created", "?order=up", "?archived=maybe"} {
		expectError(t, do(t, h, http.MethodGet, "/api/games"+q, nil), http.StatusBadRequest, "validation_failed")
	}
}

func TestUpdateGame(t *testing.T) {
	h := newTestHandler(t)
	completeSetup(t, h, "Ana")
	g := createGame(t, h, map[string]any{"name": "Catan", "labels": []string{"Strategy"}, "min_players": 3, "max_players": 4, "notes": "n"})
	path := fmt.Sprintf("/api/games/%d", g.ID)

	rec := do(t, h, http.MethodPatch, path, map[string]any{"name": "Catan (5th ed.)"})
	expect(t, rec, http.StatusOK)
	u := decode[gameJSON](t, rec)
	if u.Name != "Catan (5th ed.)" || fmt.Sprint(u.Labels) != "[Strategy]" || *u.MinPlayers != 3 || *u.Notes != "n" {
		t.Errorf("updated = %+v, want absent fields unchanged", u)
	}

	u = decode[gameJSON](t, do(t, h, http.MethodPatch, path, `{"labels": null, "notes": "", "max_players": null}`))
	if len(u.Labels) != 0 || u.Notes != nil || u.MaxPlayers != nil || *u.MinPlayers != 3 {
		t.Errorf("updated = %+v, want labels, notes and max_players cleared", u)
	}

	// R10 is checked against the merged values.
	e := expectError(t, do(t, h, http.MethodPatch, path, map[string]any{"max_players": 2}), http.StatusBadRequest, "validation_failed")
	if e.Fields["max_players"] != "less_than_min" {
		t.Errorf("fields = %v", e.Fields)
	}

	u = decode[gameJSON](t, do(t, h, http.MethodPatch, path, map[string]any{"archived": true}))
	if u.ArchivedAt == nil {
		t.Error("archived_at = nil after archiving")
	}
	u = decode[gameJSON](t, do(t, h, http.MethodPatch, path, map[string]any{"archived": false}))
	if u.ArchivedAt != nil {
		t.Error("archived_at set after restoring")
	}

	createGame(t, h, map[string]any{"name": "Azul"})
	expectError(t, do(t, h, http.MethodPatch, path, map[string]any{"name": "azul"}), http.StatusConflict, "game_name_taken")
	expectError(t, do(t, h, http.MethodPatch, "/api/games/999", map[string]any{"name": "X"}), http.StatusNotFound, "game_not_found")
	expectError(t, do(t, h, http.MethodGet, "/api/games/999", nil), http.StatusNotFound, "game_not_found")
	expectError(t, do(t, h, http.MethodGet, "/api/games/abc", nil), http.StatusNotFound, "game_not_found")
}

func TestDeleteGame(t *testing.T) {
	h, conn := newTestEnv(t)
	members := completeSetup(t, h, "Ana")
	played := createGame(t, h, map[string]any{"name": "Catan"})
	unplayed := createGame(t, h, map[string]any{"name": "Azul"})

	addSession(t, conn, played.ID)
	rec := do(t, h, http.MethodGet, fmt.Sprintf("/api/games/%d", played.ID), nil)
	if g := decode[gameJSON](t, rec); g.SessionCount != 1 {
		t.Errorf("session_count = %d, want 1", g.SessionCount)
	}

	// R3: a game with sessions can only be archived.
	expectError(t, do(t, h, http.MethodDelete, fmt.Sprintf("/api/games/%d", played.ID), nil), http.StatusConflict, "game_has_sessions")

	expect(t, do(t, h, http.MethodDelete, fmt.Sprintf("/api/games/%d", unplayed.ID), nil), http.StatusNoContent)
	expectError(t, do(t, h, http.MethodGet, fmt.Sprintf("/api/games/%d", unplayed.ID), nil), http.StatusNotFound, "game_not_found")
	expectError(t, do(t, h, http.MethodDelete, fmt.Sprintf("/api/games/%d", unplayed.ID), nil), http.StatusNotFound, "game_not_found")

	// A rating kept after its only session was deleted (R7) does not block deleting the game.
	if _, err := conn.Exec(`INSERT INTO session_players (session_id, member_id) VALUES (1, ?)`, members[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO ratings (member_id, game_id, stars) VALUES (?, ?, 4)`, members[0].ID, played.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`DELETE FROM sessions`); err != nil {
		t.Fatal(err)
	}
	expect(t, do(t, h, http.MethodDelete, fmt.Sprintf("/api/games/%d", played.ID), nil), http.StatusNoContent)
}

func TestGameWritesRequireSetup(t *testing.T) {
	h := newTestHandler(t)
	expectError(t, do(t, h, http.MethodPost, "/api/games", map[string]any{"name": "X"}), http.StatusConflict, "setup_required")
	expectError(t, do(t, h, http.MethodPatch, "/api/games/1", map[string]any{"name": "X"}), http.StatusConflict, "setup_required")
	expectError(t, do(t, h, http.MethodDelete, "/api/games/1", nil), http.StatusConflict, "setup_required")
	expect(t, do(t, h, http.MethodGet, "/api/games", nil), http.StatusOK)
}

func TestGameAverageDuration(t *testing.T) {
	h, conn := newTestEnv(t)
	completeSetup(t, h, "Ana")
	played := createGame(t, h, map[string]any{"name": "Catan", "est_minutes": 60})
	unplayed := createGame(t, h, map[string]any{"name": "Azul"})
	for _, minutes := range []int{100, 121} { // 110.5, rounded to 111
		if _, err := conn.Exec(`INSERT INTO sessions (game_id, played_on, duration_minutes) VALUES (?, '2026-12-01', ?)`, played.ID, minutes); err != nil {
			t.Fatal(err)
		}
	}
	addSession(t, conn, createGame(t, h, map[string]any{"name": "Hive"}).ID) // 30 minutes
	// Unplayed games sort last in both directions.
	for q, want := range map[string]string{"?sort=avg_duration": "[Hive Catan Azul]", "?sort=avg_duration&order=desc": "[Catan Hive Azul]"} {
		if got := fmt.Sprint(listGames(t, h, q)); got != want {
			t.Errorf("GET /api/games%s = %s, want %s", q, got, want)
		}
	}
	// Sessions of archived games count too.
	expect(t, do(t, h, http.MethodPatch, fmt.Sprintf("/api/games/%d", played.ID), map[string]any{"archived": true}), http.StatusOK)

	g := decode[gameJSON](t, do(t, h, http.MethodGet, fmt.Sprintf("/api/games/%d", played.ID), nil))
	if g.AvgMinutes == nil || *g.AvgMinutes != 111 || *g.EstMinutes != 60 {
		t.Errorf("detail: avg_minutes = %v, est_minutes = %v, want 111 and 60", g.AvgMinutes, g.EstMinutes)
	}
	for _, g := range decode[[]gameJSON](t, do(t, h, http.MethodGet, "/api/games?archived=all", nil)) {
		switch {
		case g.ID == played.ID && (g.AvgMinutes == nil || *g.AvgMinutes != 111):
			t.Errorf("list: avg_minutes = %v, want 111", g.AvgMinutes)
		case g.ID == unplayed.ID && g.AvgMinutes != nil:
			t.Errorf("unplayed: avg_minutes = %d, want null", *g.AvgMinutes)
		}
	}
}

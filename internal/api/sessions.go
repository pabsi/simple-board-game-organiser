package api

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
)

const (
	maxSessionMinutes = 1440
	dateLayout        = time.DateOnly // YYYY-MM-DD
)

type playerJSON struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Color    *string `json:"color"`
	Archived bool    `json:"archived"`
	Won      bool    `json:"won"`
}

type sessionJSON struct {
	ID              int64        `json:"id"`
	GameID          int64        `json:"game_id"`
	GameName        string       `json:"game_name"`
	GameImage       *string      `json:"game_image"`
	PlayedOn        string       `json:"played_on"`
	DurationMinutes int64        `json:"duration_minutes"`
	Notes           *string      `json:"notes"`
	CreatedAt       string       `json:"created_at"`
	Players         []playerJSON `json:"players"`
}

func toSessionJSON(s sqlc.ListSessionsRow, players []playerJSON) sessionJSON {
	if players == nil {
		players = []playerJSON{}
	}
	return sessionJSON{
		ID:              s.ID,
		GameID:          s.GameID,
		GameName:        s.GameName,
		GameImage:       imageURL(s.GameImage, s.GameImageFile),
		PlayedOn:        s.PlayedOn,
		DurationMinutes: s.DurationMinutes,
		Notes:           stringPtr(s.Notes),
		CreatedAt:       s.CreatedAt,
		Players:         players,
	}
}

func toPlayerJSON(id int64, name string, color, archivedAt sql.NullString, won int64) playerJSON {
	return playerJSON{ID: id, Name: name, Color: stringPtr(color), Archived: archivedAt.Valid, Won: won == 1}
}

// sessionInput is the body of POST /api/sessions and PATCH /api/sessions/{id}.
// For PATCH absent fields are unchanged, member_ids replaces the players and
// winner_ids replaces the winners. Winners who are no longer players are dropped.
type sessionInput struct {
	GameID          optional[int64]   `json:"game_id"`
	PlayedOn        optional[string]  `json:"played_on"`
	DurationMinutes optional[int64]   `json:"duration_minutes"`
	Notes           optional[string]  `json:"notes"`
	MemberIDs       optional[[]int64] `json:"member_ids"`
	WinnerIDs       optional[[]int64] `json:"winner_ids"`
}

// sessionValues are the merged values validated and stored for a session.
type sessionValues struct {
	gameID    int64
	playedOn  string
	minutes   int64
	notes     sql.NullString
	memberIDs []int64
	winnerIDs []int64
}

func (in sessionInput) apply(v *sessionValues) {
	if in.GameID.Set {
		v.gameID = in.GameID.Value // null → 0 → required
	}
	if in.PlayedOn.Set {
		v.playedOn = strings.TrimSpace(in.PlayedOn.Value)
	}
	if in.DurationMinutes.Set {
		v.minutes = in.DurationMinutes.Value
	}
	applyString(&v.notes, in.Notes)
	if in.MemberIDs.Set {
		ids := slices.Clone(in.MemberIDs.Value)
		slices.Sort(ids)
		v.memberIDs = slices.Compact(ids) // duplicates are ignored
		if !in.WinnerIDs.Set {
			v.winnerIDs = slices.DeleteFunc(slices.Clone(v.winnerIDs), func(id int64) bool { return !slices.Contains(v.memberIDs, id) })
		}
	}
	if in.WinnerIDs.Set {
		ids := slices.Clone(in.WinnerIDs.Value)
		slices.Sort(ids)
		v.winnerIDs = slices.Compact(ids)
	}
}

// validateSessionFields checks the values that need no database lookups.
func validateSessionFields(v sessionValues, today time.Time) map[string]string {
	fields := map[string]string{}
	if v.gameID <= 0 {
		fields["game_id"] = "required"
	}

	// Future dates are allowed: the session is scheduled (R13).
	switch d, err := time.Parse(dateLayout, v.playedOn); {
	case v.playedOn == "":
		fields["played_on"] = "required"
	case err != nil:
		fields["played_on"] = "invalid"
	// One day of slack: the browser's "today" may be ahead of the server's UTC date.
	case len(v.winnerIDs) > 0 && d.After(today.Truncate(24*time.Hour).AddDate(0, 0, 1)):
		fields["winner_ids"] = "scheduled" // R13: nobody has won a game not played yet
	}

	if v.minutes < 1 || v.minutes > maxSessionMinutes {
		fields["duration_minutes"] = "out_of_range"
	}
	if v.notes.Valid && utf8.RuneCountInString(v.notes.String) > maxNotesLen {
		fields["notes"] = "too_long"
	}
	if len(v.memberIDs) == 0 {
		fields["member_ids"] = "required" // R4
	}
	for _, id := range v.winnerIDs {
		if !slices.Contains(v.memberIDs, id) {
			fields["winner_ids"] = "not_player" // R12
		}
	}
	return fields
}

// validateSessionRefs checks the game and players against the database.
// New sessions need an active game; on edit the current game may stay even if
// archived. Players must be active members (R2, R4), except that archived
// members already in the session may stay.
func validateSessionRefs(r *http.Request, q *sqlc.Queries, v sessionValues, currentGameID int64, currentPlayers []int64, fields map[string]string) error {
	if _, bad := fields["game_id"]; !bad {
		g, err := q.GetGame(r.Context(), v.gameID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			fields["game_id"] = "not_found"
		case err != nil:
			return err
		case g.ArchivedAt.Valid && g.ID != currentGameID:
			fields["game_id"] = "archived"
		}
	}

	for _, id := range v.memberIDs {
		m, err := q.GetMember(r.Context(), id)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			fields["member_ids"] = "not_found"
		case err != nil:
			return err
		case m.ArchivedAt.Valid && !slices.Contains(currentPlayers, id):
			fields["member_ids"] = "archived"
		}
	}
	return nil
}

func setPlayers(r *http.Request, q *sqlc.Queries, sessionID int64, v sessionValues) error {
	if err := q.DeleteSessionPlayers(r.Context(), sessionID); err != nil {
		return err
	}
	for _, id := range v.memberIDs {
		var won int64
		if slices.Contains(v.winnerIDs, id) {
			won = 1
		}
		if err := q.AddSessionPlayer(r.Context(), sqlc.AddSessionPlayerParams{SessionID: sessionID, MemberID: id, Won: won}); err != nil {
			return err
		}
	}
	return nil
}

func loadSession(r *http.Request, q *sqlc.Queries, id int64) (sessionJSON, error) {
	row, err := q.GetSession(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return sessionJSON{}, errNotFound
	}
	if err != nil {
		return sessionJSON{}, err
	}
	rows, err := q.ListSessionPlayers(r.Context(), id)
	if err != nil {
		return sessionJSON{}, err
	}
	players := make([]playerJSON, len(rows))
	for i, p := range rows {
		players[i] = toPlayerJSON(p.ID, p.Name, p.Color, p.ArchivedAt, p.Won)
	}
	return toSessionJSON(sqlc.ListSessionsRow(row), players), nil
}

// listSessions returns sessions newest first, optionally filtered by game_id,
// member_id and an inclusive from/to date range (YYYY-MM-DD).
func (s *server) listSessions(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	fields := map[string]string{}
	idParam := func(name string) sql.NullInt64 {
		v := qs.Get(name)
		if v == "" {
			return sql.NullInt64{}
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			fields[name] = "invalid"
		}
		return sql.NullInt64{Int64: n, Valid: true}
	}
	dateParam := func(name string) sql.NullString {
		v := qs.Get(name)
		if v == "" {
			return sql.NullString{}
		}
		if _, err := time.Parse(dateLayout, v); err != nil {
			fields[name] = "invalid"
		}
		return sql.NullString{String: v, Valid: true}
	}
	params := sqlc.ListSessionsParams{
		GameID:   idParam("game_id"),
		MemberID: idParam("member_id"),
		FromDate: dateParam("from"),
		ToDate:   dateParam("to"),
	}
	if len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	sessions, err := s.q.ListSessions(r.Context(), params)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	playerRows, err := s.q.ListAllSessionPlayers(r.Context())
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	players := map[int64][]playerJSON{}
	for _, p := range playerRows {
		players[p.SessionID] = append(players[p.SessionID], toPlayerJSON(p.ID, p.Name, p.Color, p.ArchivedAt, p.Won))
	}

	out := make([]sessionJSON, len(sessions))
	for i, row := range sessions {
		out[i] = toSessionJSON(row, players[row.ID])
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "session_not_found", "session not found")
		return
	}
	out, err := loadSession(r, s.q, id)
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "session_not_found", "session not found")
	case err != nil:
		writeInternal(w, r, err)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

func (s *server) createSession(w http.ResponseWriter, r *http.Request) {
	var in sessionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	var v sessionValues
	in.apply(&v)
	fields := validateSessionFields(v, time.Now().UTC())

	var out sessionJSON
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		if err := validateSessionRefs(r, q, v, 0, nil, fields); err != nil || len(fields) > 0 {
			return err
		}
		id, err := q.CreateSession(r.Context(), sqlc.CreateSessionParams{
			GameID: v.gameID, PlayedOn: v.playedOn, DurationMinutes: v.minutes, Notes: v.notes,
		})
		if err != nil {
			return err
		}
		if err := setPlayers(r, q, id, v); err != nil {
			return err
		}
		out, err = loadSession(r, q, id)
		return err
	})
	switch {
	case err != nil:
		writeInternal(w, r, err)
	case len(fields) > 0:
		writeValidation(w, fields)
	default:
		writeJSON(w, http.StatusCreated, out)
	}
}

func (s *server) updateSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "session_not_found", "session not found")
		return
	}
	var in sessionInput
	if !decodeJSON(w, r, &in) {
		return
	}

	var (
		out    sessionJSON
		fields map[string]string
	)
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		current, err := loadSession(r, q, id)
		if err != nil {
			return err
		}
		currentPlayers := make([]int64, len(current.Players))
		var currentWinners []int64
		for i, p := range current.Players {
			currentPlayers[i] = p.ID
			if p.Won {
				currentWinners = append(currentWinners, p.ID)
			}
		}

		v := sessionValues{
			gameID:    current.GameID,
			playedOn:  current.PlayedOn,
			minutes:   current.DurationMinutes,
			notes:     nullString(current.Notes),
			memberIDs: currentPlayers,
			winnerIDs: currentWinners,
		}
		in.apply(&v)
		fields = validateSessionFields(v, time.Now().UTC())
		if err := validateSessionRefs(r, q, v, current.GameID, currentPlayers, fields); err != nil || len(fields) > 0 {
			return err
		}

		if err := q.UpdateSession(r.Context(), sqlc.UpdateSessionParams{
			ID: id, GameID: v.gameID, PlayedOn: v.playedOn, DurationMinutes: v.minutes, Notes: v.notes,
		}); err != nil {
			return err
		}
		if in.MemberIDs.Set || in.WinnerIDs.Set {
			if err := setPlayers(r, q, id, v); err != nil {
				return err
			}
		}
		out, err = loadSession(r, q, id)
		return err
	})
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "session_not_found", "session not found")
	case err != nil:
		writeInternal(w, r, err)
	case len(fields) > 0:
		writeValidation(w, fields)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

// deleteSession deletes a session and its players. Ratings are kept, even if
// this was the member's only session of the game (R7).
func (s *server) deleteSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "session_not_found", "session not found")
		return
	}
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		if _, err := q.GetSession(r.Context(), id); errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		} else if err != nil {
			return err
		}
		return q.DeleteSession(r.Context(), id)
	})
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "session_not_found", "session not found")
	case err != nil:
		writeInternal(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

type scoreJSON struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Color    *string `json:"color"`
	Archived bool    `json:"archived"`
	Wins     int64   `json:"wins"`
	Plays    int64   `json:"plays"`
	// The game(s) this member has won most often; several on a tie.
	TopGames []topGameJSON `json:"top_games"`
}

type topGameJSON struct {
	GameID int64   `json:"game_id"`
	Name   string  `json:"name"`
	Image  *string `json:"image"`
}

// scoreboard returns every member who played a session with a winner, ranked
// by wins, then win rate, with the games each has won most often (R12).
func (s *server) scoreboard(w http.ResponseWriter, r *http.Request) {
	rows, err := s.q.Scoreboard(r.Context())
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	tops, err := s.q.ScoreboardTopGames(r.Context())
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	topGames := map[int64][]topGameJSON{}
	for _, g := range tops {
		topGames[g.MemberID] = append(topGames[g.MemberID], topGameJSON{GameID: g.GameID, Name: g.GameName, Image: imageURL(g.GameImage, g.GameImageFile)})
	}
	out := make([]scoreJSON, len(rows))
	for i, row := range rows {
		out[i] = scoreJSON{
			ID: row.ID, Name: row.Name, Color: stringPtr(row.Color), Archived: row.ArchivedAt.Valid,
			Wins: row.Wins, Plays: row.Plays, TopGames: topGames[row.ID],
		}
		if out[i].TopGames == nil {
			out[i].TopGames = []topGameJSON{} // [] rather than null for members with no wins
		}
	}
	writeJSON(w, http.StatusOK, out)
}

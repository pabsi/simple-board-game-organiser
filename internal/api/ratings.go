package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
)

// raterJSON is one member's entry in a game's ratings: everyone who played
// the game, plus anyone whose rating outlived their sessions (R7).
type raterJSON struct {
	MemberID  int64   `json:"member_id"`
	Name      string  `json:"name"`
	Color     *string `json:"color"`
	Archived  bool    `json:"archived"`
	Plays     int64   `json:"plays"`
	Stars     *int64  `json:"stars"`
	UpdatedAt *string `json:"updated_at"`
	// CanRate is false until the member has played the game (R5).
	CanRate bool `json:"can_rate"`
}

type gameRatingsJSON struct {
	GameID      int64       `json:"game_id"`
	AvgRating   *float64    `json:"avg_rating"`
	RatingCount int64       `json:"rating_count"`
	Members     []raterJSON `json:"members"`
}

// ratingStats summarises a game's ratings.
type ratingStats struct {
	avg   float64
	count int64
}

func (r ratingStats) avgPtr() *float64 {
	if r.count == 0 {
		return nil
	}
	return &r.avg
}

func (s *server) ratingStats(r *http.Request) (map[int64]ratingStats, error) {
	rows, err := s.q.GameRatingStats(r.Context())
	if err != nil {
		return nil, err
	}
	out := make(map[int64]ratingStats, len(rows))
	for _, row := range rows {
		out[row.GameID] = ratingStats{avg: row.AvgStars, count: row.RatingCount}
	}
	return out, nil
}

func getRatingStats(r *http.Request, q *sqlc.Queries, gameID int64) (ratingStats, error) {
	rows, err := q.GameRatingStatsFor(r.Context(), gameID)
	if err != nil || len(rows) == 0 {
		return ratingStats{}, err
	}
	return ratingStats{avg: rows[0].AvgStars, count: rows[0].RatingCount}, nil
}

func loadGameRatings(r *http.Request, q *sqlc.Queries, gameID int64) (gameRatingsJSON, error) {
	if _, err := q.GetGame(r.Context(), gameID); errors.Is(err, sql.ErrNoRows) {
		return gameRatingsJSON{}, errGameNotFound
	} else if err != nil {
		return gameRatingsJSON{}, err
	}
	st, err := getRatingStats(r, q, gameID)
	if err != nil {
		return gameRatingsJSON{}, err
	}
	rows, err := q.ListGameRaters(r.Context(), gameID)
	if err != nil {
		return gameRatingsJSON{}, err
	}
	out := gameRatingsJSON{GameID: gameID, AvgRating: st.avgPtr(), RatingCount: st.count, Members: make([]raterJSON, len(rows))}
	for i, row := range rows {
		out.Members[i] = raterJSON{
			MemberID:  row.ID,
			Name:      row.Name,
			Color:     stringPtr(row.Color),
			Archived:  row.ArchivedAt.Valid,
			Plays:     row.Plays,
			Stars:     int64Ptr(row.Stars),
			UpdatedAt: stringPtr(row.UpdatedAt),
			CanRate:   row.Plays > 0,
		}
	}
	return out, nil
}

var (
	errGameNotFound   = errors.New("game not found")
	errMemberNotFound = errors.New("member not found")
	errRatingNotFound = errors.New("rating not found")
	errNotPlayed      = errors.New("rating requires play")
)

func writeRatingError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errGameNotFound):
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
	case errors.Is(err, errMemberNotFound):
		writeError(w, http.StatusNotFound, "member_not_found", "member not found")
	case errors.Is(err, errRatingNotFound):
		writeError(w, http.StatusNotFound, "rating_not_found", "rating not found")
	case errors.Is(err, errNotPlayed), isRatingTrigger(err):
		writeError(w, http.StatusConflict, "rating_requires_play", "members can only rate games they have played")
	default:
		writeInternal(w, r, err)
	}
}

// isRatingTrigger reports whether err comes from the ratings_require_play
// triggers (the database backstop for R5).
func isRatingTrigger(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_TRIGGER &&
		strings.Contains(se.Error(), "rating_requires_play")
}

// ratingPath parses {id} (game) and {memberId}.
func ratingPath(r *http.Request) (gameID, memberID int64, err error) {
	gameID, ok := pathID(r)
	if !ok {
		return 0, 0, errGameNotFound
	}
	memberID, perr := strconv.ParseInt(r.PathValue("memberId"), 10, 64)
	if perr != nil || memberID <= 0 {
		return 0, 0, errMemberNotFound
	}
	return gameID, memberID, nil
}

// ratingRefs checks that the game and member exist.
func ratingRefs(r *http.Request, q *sqlc.Queries, gameID, memberID int64) error {
	if _, err := q.GetGame(r.Context(), gameID); errors.Is(err, sql.ErrNoRows) {
		return errGameNotFound
	} else if err != nil {
		return err
	}
	if _, err := q.GetMember(r.Context(), memberID); errors.Is(err, sql.ErrNoRows) {
		return errMemberNotFound
	} else if err != nil {
		return err
	}
	return nil
}

// listGameRatings returns a game's average rating and one entry per member
// who played or rated it, ordered by name.
func (s *server) listGameRatings(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeRatingError(w, r, errGameNotFound)
		return
	}
	out, err := loadGameRatings(r, s.q, id)
	if err != nil {
		writeRatingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type ratingInput struct {
	Stars optional[int64] `json:"stars"`
}

// putRating sets a member's rating of a game (R6: one per member and game;
// rating again overwrites). Only members who played the game may rate it (R5).
// The response is the game's updated ratings.
func (s *server) putRating(w http.ResponseWriter, r *http.Request) {
	gameID, memberID, err := ratingPath(r)
	if err != nil {
		writeRatingError(w, r, err)
		return
	}
	var in ratingInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !in.Stars.Set || in.Stars.Null {
		writeValidation(w, map[string]string{"stars": "required"})
		return
	}
	if in.Stars.Value < 1 || in.Stars.Value > 5 {
		writeValidation(w, map[string]string{"stars": "out_of_range"})
		return
	}

	var out gameRatingsJSON
	err = s.inTx(r.Context(), func(q *sqlc.Queries) error {
		if err := ratingRefs(r, q, gameID, memberID); err != nil {
			return err
		}
		plays, err := q.CountMemberPlays(r.Context(), sqlc.CountMemberPlaysParams{MemberID: memberID, GameID: gameID})
		if err != nil {
			return err
		}
		if plays == 0 {
			return errNotPlayed
		}
		if _, err := q.UpsertRating(r.Context(), sqlc.UpsertRatingParams{MemberID: memberID, GameID: gameID, Stars: in.Stars.Value}); err != nil {
			return err
		}
		out, err = loadGameRatings(r, q, gameID)
		return err
	})
	if err != nil {
		writeRatingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// deleteRating removes a member's rating of a game. This is allowed even when
// the member no longer has sessions of the game (a rating kept under R7).
// The response is the game's updated ratings.
func (s *server) deleteRating(w http.ResponseWriter, r *http.Request) {
	gameID, memberID, err := ratingPath(r)
	if err != nil {
		writeRatingError(w, r, err)
		return
	}
	var out gameRatingsJSON
	err = s.inTx(r.Context(), func(q *sqlc.Queries) error {
		if err := ratingRefs(r, q, gameID, memberID); err != nil {
			return err
		}
		n, err := q.DeleteRating(r.Context(), sqlc.DeleteRatingParams{MemberID: memberID, GameID: gameID})
		if err != nil {
			return err
		}
		if n == 0 {
			return errRatingNotFound
		}
		out, err = loadGameRatings(r, q, gameID)
		return err
	})
	if err != nil {
		writeRatingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

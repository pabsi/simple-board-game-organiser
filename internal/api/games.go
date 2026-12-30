package api

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
	"github.com/pabsi/simple-board-game-organiser/internal/scrape"
)

// Limits for game fields (PLAN.md §5 R9, R10).
const (
	maxGameNameLen = 100
	maxLabelLen    = 40
	maxLabels      = 10
	maxNotesLen    = 2000
	maxLinkLen     = 500
	maxPlayers     = 99
	maxEstMinutes  = 1440
)

type gameJSON struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Labels       []string `json:"labels"`
	MinPlayers   *int64   `json:"min_players"`
	MaxPlayers   *int64   `json:"max_players"`
	EstMinutes   *int64   `json:"est_minutes"`
	Link         *string  `json:"link"`
	OnlineURL    *string  `json:"online_game_url"` // where the game is played online, e.g. Board Game Arena
	Image        *string  `json:"image"`           // the picture to show: the local copy if downloaded, else the external URL
	ImageSource  *string  `json:"image_source"`    // the external URL, as typed or fetched; what the form edits as "image"
	Notes        *string  `json:"notes"`
	OwnedBy      *int64   `json:"owned_by"` // a member's id; null when the game is yours
	ArchivedAt   *string  `json:"archived_at"`
	SessionCount int64    `json:"session_count"`
	LastPlayedOn *string  `json:"last_played_on"`
	AvgMinutes   *int64   `json:"avg_minutes"`
	AvgRating    *float64 `json:"avg_rating"`
	RatingCount  int64    `json:"rating_count"`
	// Set by POST and PATCH when the picture could not be downloaded: the external URL is shown instead.
	ImageDownloadFailed bool `json:"image_download_failed,omitempty"`
}

// gameStats summarises a game's play sessions.
type gameStats struct {
	sessions   int64
	lastPlayed string // YYYY-MM-DD, "" if never played
	avgMinutes int64  // rounded average session duration, 0 if never played
}

func toGameJSON(g sqlc.Game, st gameStats, rs ratingStats) gameJSON {
	var last *string
	if st.lastPlayed != "" {
		last = &st.lastPlayed
	}
	var avg *int64
	if st.avgMinutes > 0 {
		avg = &st.avgMinutes
	}
	return gameJSON{
		ID:           g.ID,
		Name:         g.Name,
		Labels:       splitLabels(g.Labels),
		MinPlayers:   int64Ptr(g.MinPlayers),
		MaxPlayers:   int64Ptr(g.MaxPlayers),
		EstMinutes:   int64Ptr(g.EstMinutes),
		Link:         stringPtr(g.Link),
		OnlineURL:    stringPtr(g.OnlineGameUrl),
		Image:        imageURL(g.Image, g.ImageFile),
		ImageSource:  stringPtr(g.Image),
		Notes:        stringPtr(g.Notes),
		OwnedBy:      int64Ptr(g.OwnedBy),
		ArchivedAt:   stringPtr(g.ArchivedAt),
		SessionCount: st.sessions,
		LastPlayedOn: last,
		AvgMinutes:   avg,
		AvgRating:    rs.avgPtr(),
		RatingCount:  rs.count,
	}
}

// gameInput is the body of POST /api/games and PATCH /api/games/{id}. For
// POST absent fields take their defaults; for PATCH they are left unchanged.
// null clears nullable fields; empty strings are treated as null.
type gameInput struct {
	Name       optional[string]   `json:"name"`
	Labels     optional[[]string] `json:"labels"`
	MinPlayers optional[int64]    `json:"min_players"`
	MaxPlayers optional[int64]    `json:"max_players"`
	EstMinutes optional[int64]    `json:"est_minutes"`
	Link       optional[string]   `json:"link"`
	OnlineURL  optional[string]   `json:"online_game_url"`
	Image      optional[string]   `json:"image"`
	Notes      optional[string]   `json:"notes"`
	OwnedBy    optional[int64]    `json:"owned_by"`
	Archived   optional[bool]     `json:"archived"`
}

// apply merges the input into v, normalising strings.
func (in gameInput) apply(v *sqlc.UpdateGameParams) {
	if in.Name.Set {
		v.Name = strings.TrimSpace(in.Name.Value) // null → "" → required
	}
	if in.Labels.Set {
		v.Labels = joinLabels(in.Labels.Value)
	}
	applyInt(&v.MinPlayers, in.MinPlayers)
	applyInt(&v.MaxPlayers, in.MaxPlayers)
	applyInt(&v.EstMinutes, in.EstMinutes)
	applyString(&v.Link, in.Link)
	applyString(&v.OnlineGameUrl, in.OnlineURL)
	applyString(&v.Image, in.Image)
	applyString(&v.Notes, in.Notes)
	applyInt(&v.OwnedBy, in.OwnedBy)
	if in.Archived.Set {
		switch {
		case in.Archived.Value && !v.ArchivedAt.Valid:
			v.ArchivedAt = sql.NullString{String: now(), Valid: true}
		case !in.Archived.Value:
			v.ArchivedAt = sql.NullString{}
		}
	}
}

func applyString(dst *sql.NullString, o optional[string]) {
	if !o.Set {
		return
	}
	s := strings.TrimSpace(o.Value)
	*dst = sql.NullString{String: s, Valid: !o.Null && s != ""}
}

// shortcut: labels live comma-separated in games.labels and are filtered in Go;
// move them to a game_labels table if they ever need to be queried in SQL.

// splitLabels parses the stored labels. A comma inside a label splits it.
func splitLabels(s sql.NullString) []string {
	labels := []string{}
	for l := range strings.SplitSeq(s.String, ",") {
		if l = strings.TrimSpace(l); l != "" {
			labels = append(labels, l)
		}
	}
	return labels
}

// joinLabels trims labels and drops empty and case-insensitive duplicates.
func joinLabels(in []string) sql.NullString {
	var out []string
	for _, l := range splitLabels(sql.NullString{String: strings.Join(in, ",")}) {
		if !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, l) }) {
			out = append(out, l)
		}
	}
	return sql.NullString{String: strings.Join(out, ", "), Valid: len(out) > 0}
}

func applyInt(dst *sql.NullInt64, o optional[int64]) {
	if o.Set {
		*dst = sql.NullInt64{Int64: o.Value, Valid: !o.Null}
	}
}

// validateGame checks the merged values (R9, R10) and returns field errors.
func validateGame(v sqlc.UpdateGameParams) map[string]string {
	fields := map[string]string{}
	tooLong := func(field string, s sql.NullString, limit int) {
		if s.Valid && utf8.RuneCountInString(s.String) > limit {
			fields[field] = "too_long"
		}
	}
	inRange := func(field string, n sql.NullInt64, lo, hi int64) bool {
		if n.Valid && (n.Int64 < lo || n.Int64 > hi) {
			fields[field] = "out_of_range"
			return false
		}
		return true
	}

	switch {
	case v.Name == "":
		fields["name"] = "required"
	case utf8.RuneCountInString(v.Name) > maxGameNameLen:
		fields["name"] = "too_long"
	}
	labels := splitLabels(v.Labels)
	if len(labels) > maxLabels {
		fields["labels"] = "too_many"
	}
	for _, l := range labels {
		if utf8.RuneCountInString(l) > maxLabelLen {
			fields["labels"] = "too_long"
		}
	}
	tooLong("notes", v.Notes, maxNotesLen)

	minOK := inRange("min_players", v.MinPlayers, 1, maxPlayers)
	maxOK := inRange("max_players", v.MaxPlayers, 1, maxPlayers)
	if minOK && maxOK && v.MinPlayers.Valid && v.MaxPlayers.Valid && v.MaxPlayers.Int64 < v.MinPlayers.Int64 {
		fields["max_players"] = "less_than_min"
	}
	inRange("est_minutes", v.EstMinutes, 1, maxEstMinutes)

	httpsURL := func(field string, s sql.NullString) {
		if s.Valid && utf8.RuneCountInString(s.String) > maxLinkLen {
			fields[field] = "too_long"
		} else if s.Valid && !isHTTPSURL(s.String) {
			fields[field] = "invalid_https_url"
		}
	}
	httpsURL("link", v.Link)
	httpsURL("online_game_url", v.OnlineGameUrl)
	httpsURL("image", v.Image)
	return fields
}

// checkOwner records an owned_by field error unless the owner is empty, unchanged
// from current, or an active member: archived members keep the games they own but get no new ones.
func checkOwner(r *http.Request, q *sqlc.Queries, owner, current sql.NullInt64, fields map[string]string) error {
	if !owner.Valid || owner == current {
		return nil
	}
	m, err := q.GetMember(r.Context(), owner.Int64)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		fields["owned_by"] = "not_found"
	case err != nil:
		return err
	case m.ArchivedAt.Valid:
		fields["owned_by"] = "archived"
	}
	return nil
}

// isHTTPSURL reports whether s is an absolute https URL with a host and no credentials (R9).
func isHTTPSURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// reuseLabelSpelling replaces each label with the spelling already used by
// another game when they match case-insensitively (R8).
func reuseLabelSpelling(r *http.Request, q *sqlc.Queries, v *sqlc.UpdateGameParams) error {
	if !v.Labels.Valid {
		return nil
	}
	spellings, err := labelSpellings(r, q, v.ID)
	if err != nil {
		return err
	}
	labels := splitLabels(v.Labels)
	for i, l := range labels {
		labels[i] = cmp.Or(spellings[strings.ToLower(l)], l)
	}
	v.Labels = joinLabels(labels)
	return nil
}

// labelSpellings maps each lower-cased label of every game except excludeID
// to its first spelling.
func labelSpellings(r *http.Request, q *sqlc.Queries, excludeID int64) (map[string]string, error) {
	rows, err := q.ListGameLabels(r.Context(), excludeID)
	if err != nil {
		return nil, err
	}
	spellings := map[string]string{}
	for _, row := range rows {
		for _, l := range splitLabels(row) {
			if _, ok := spellings[strings.ToLower(l)]; !ok {
				spellings[strings.ToLower(l)] = l
			}
		}
	}
	return spellings, nil
}

// gameRow is a game with its play stats, as listed and sorted by GET /api/games.
type gameRow struct {
	sqlc.Game
	gameStats
	ratings ratingStats
}

// Sort keys for GET /api/games. Values that are not set always sort last.
var gameSorts = map[string]func(a, b gameRow) int{
	"name":         func(a, b gameRow) int { return 0 }, // name is the tie-breaker for every sort
	"duration":     func(a, b gameRow) int { return cmp.Compare(a.EstMinutes.Int64, b.EstMinutes.Int64) },
	"avg_duration": func(a, b gameRow) int { return cmp.Compare(a.avgMinutes, b.avgMinutes) },
	"players":      func(a, b gameRow) int { return cmp.Compare(a.MaxPlayers.Int64, b.MaxPlayers.Int64) },
	"plays":        func(a, b gameRow) int { return cmp.Compare(a.sessions, b.sessions) },
	"last_played":  func(a, b gameRow) int { return cmp.Compare(a.lastPlayed, b.lastPlayed) },
	"rating":       func(a, b gameRow) int { return cmp.Compare(a.ratings.avg, b.ratings.avg) },
}

// gameSortIsNull reports, per sort key, whether a game has no value to sort by.
var gameSortIsNull = map[string]func(g gameRow) bool{
	"duration":     func(g gameRow) bool { return !g.EstMinutes.Valid },
	"avg_duration": func(g gameRow) bool { return g.avgMinutes == 0 },
	"players":      func(g gameRow) bool { return !g.MaxPlayers.Valid },
	"last_played":  func(g gameRow) bool { return g.lastPlayed == "" },
	"rating":       func(g gameRow) bool { return g.ratings.count == 0 },
}

type gameListParams struct {
	q, archived, sort string
	labels            []string // lower-cased; a game must have all of them
	desc              bool
}

func parseGameListParams(r *http.Request) (gameListParams, map[string]string) {
	qs := r.URL.Query()
	p := gameListParams{
		q:        strings.ToLower(strings.TrimSpace(qs.Get("q"))),
		archived: qs.Get("archived"),
		sort:     cmp.Or(qs.Get("sort"), "name"),
	}
	for _, l := range qs["label"] {
		if l = strings.ToLower(strings.TrimSpace(l)); l != "" {
			p.labels = append(p.labels, l)
		}
	}
	fields := map[string]string{}

	if p.archived != "" && p.archived != "true" && p.archived != "false" && p.archived != "all" {
		fields["archived"] = "invalid"
	}
	if _, ok := gameSorts[p.sort]; !ok {
		fields["sort"] = "invalid"
	}
	switch qs.Get("order") {
	case "", "asc":
	case "desc":
		p.desc = true
	default:
		fields["order"] = "invalid"
	}
	return p, fields
}

func (p gameListParams) match(g sqlc.Game) bool {
	switch p.archived {
	case "", "false":
		if g.ArchivedAt.Valid {
			return false
		}
	case "true":
		if !g.ArchivedAt.Valid {
			return false
		}
	}
	if p.q != "" && !strings.Contains(strings.ToLower(g.Name), p.q) {
		return false
	}
	if len(p.labels) > 0 {
		labels := strings.ToLower(", " + strings.Join(splitLabels(g.Labels), ", ") + ", ")
		for _, l := range p.labels {
			if !strings.Contains(labels, ", "+l+", ") {
				return false
			}
		}
	}
	return true
}

// listGames returns games filtered by q (name contains), label (repeatable; all must match)
// and archived (default: active only; true: archived only; all), sorted
// by sort (name, duration, avg_duration, players, plays, last_played, rating) and
// order (asc, desc).
// Names compare with Unicode collation, so accents sort next to their base letter.
func (s *server) listGames(w http.ResponseWriter, r *http.Request) {
	p, fields := parseGameListParams(r)
	if len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	games, err := s.q.ListGames(r.Context())
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	stats, err := s.gameStats(r)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	ratings, err := s.ratingStats(r)
	if err != nil {
		writeInternal(w, r, err)
		return
	}

	rows := make([]gameRow, 0, len(games))
	for _, g := range games {
		if p.match(g) {
			rows = append(rows, gameRow{g, stats[g.ID], ratings[g.ID]})
		}
	}

	coll := collate.New(language.Und, collate.IgnoreCase) // not safe for concurrent use: one per request
	byKey, isNull := gameSorts[p.sort], gameSortIsNull[p.sort]
	slices.SortStableFunc(rows, func(a, b gameRow) int {
		if isNull != nil {
			if an, bn := isNull(a), isNull(b); an != bn {
				if an {
					return 1
				}
				return -1
			}
		}
		names := coll.CompareString(a.Name, b.Name)
		if p.sort == "name" {
			if p.desc {
				return -names
			}
			return names
		}
		// order applies to the sort key only; ties always break by name A→Z.
		c := byKey(a, b)
		if p.desc {
			c = -c
		}
		return cmp.Or(c, names)
	})

	out := make([]gameJSON, len(rows))
	for i, row := range rows {
		out[i] = toGameJSON(row.Game, row.gameStats, row.ratings)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) gameStats(r *http.Request) (map[int64]gameStats, error) {
	rows, err := s.q.GameSessionStats(r.Context())
	if err != nil {
		return nil, err
	}
	stats := make(map[int64]gameStats, len(rows))
	for _, row := range rows {
		stats[row.GameID] = gameStats{sessions: row.SessionCount, lastPlayed: row.LastPlayedOn, avgMinutes: row.AvgMinutes}
	}
	return stats, nil
}

func getGameStats(r *http.Request, q *sqlc.Queries, id int64) (gameStats, error) {
	row, err := q.GetGameSessionStats(r.Context(), id)
	return gameStats{sessions: row.SessionCount, lastPlayed: row.LastPlayedOn, avgMinutes: row.AvgMinutes}, err
}

func (s *server) getGame(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
		return
	}
	g, err := s.q.GetGame(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	st, err := getGameStats(r, s.q, id)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	rs, err := getRatingStats(r, s.q, id)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toGameJSON(g, st, rs))
}

func (s *server) createGame(w http.ResponseWriter, r *http.Request) {
	var in gameInput
	if !decodeJSON(w, r, &in) {
		return
	}
	var v sqlc.UpdateGameParams
	in.apply(&v)
	if fields := validateGame(v); len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	var created sqlc.Game
	fields := map[string]string{}
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		if err := checkOwner(r, q, v.OwnedBy, sql.NullInt64{}, fields); err != nil || len(fields) > 0 {
			return err
		}
		if err := reuseLabelSpelling(r, q, &v); err != nil {
			return err
		}
		var err error
		created, err = q.CreateGame(r.Context(), sqlc.CreateGameParams{
			Name: v.Name, Labels: v.Labels, MinPlayers: v.MinPlayers, MaxPlayers: v.MaxPlayers,
			EstMinutes: v.EstMinutes, Link: v.Link, OnlineGameUrl: v.OnlineGameUrl, Image: v.Image, Notes: v.Notes, OwnedBy: v.OwnedBy,
		})
		if err != nil || !v.ArchivedAt.Valid {
			return err
		}
		v.ID = created.ID
		v.Labels = created.Labels
		created, err = q.UpdateGame(r.Context(), v)
		return err
	})
	switch {
	case isUniqueViolation(err):
		writeError(w, http.StatusConflict, "game_name_taken", "a game with that name already exists")
	case err != nil:
		writeInternal(w, r, err)
	case len(fields) > 0:
		writeValidation(w, fields)
	default:
		extendWriteDeadline(w, autoFetchImageTimeout+downloadImageTimeout+5*time.Second)
		created = s.autoFetchImage(r, created)
		failed := s.storeGameImage(r.Context(), &created)
		out := toGameJSON(created, gameStats{}, ratingStats{})
		out.ImageDownloadFailed = failed
		writeJSON(w, http.StatusCreated, out)
	}
}

func (s *server) updateGame(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
		return
	}
	var in gameInput
	if !decodeJSON(w, r, &in) {
		return
	}

	var (
		updated sqlc.Game
		old     sqlc.Game
		stats   gameStats
		ratings ratingStats
		fields  map[string]string
	)
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		g, err := q.GetGame(r.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		old = g
		v := sqlc.UpdateGameParams{
			ID: g.ID, Name: g.Name, Labels: g.Labels, MinPlayers: g.MinPlayers, MaxPlayers: g.MaxPlayers,
			EstMinutes: g.EstMinutes, Link: g.Link, OnlineGameUrl: g.OnlineGameUrl, Image: g.Image, ImageFile: g.ImageFile,
			Notes: g.Notes, OwnedBy: g.OwnedBy, ArchivedAt: g.ArchivedAt,
		}
		in.apply(&v)
		if v.Image != g.Image {
			v.ImageFile = sql.NullString{} // the local copy is of the old picture
		}
		fields = validateGame(v)
		if err := checkOwner(r, q, v.OwnedBy, g.OwnedBy, fields); err != nil || len(fields) > 0 {
			return err
		}
		if err := reuseLabelSpelling(r, q, &v); err != nil {
			return err
		}
		if updated, err = q.UpdateGame(r.Context(), v); err != nil {
			return err
		}
		if stats, err = getGameStats(r, q, id); err != nil {
			return err
		}
		ratings, err = getRatingStats(r, q, id)
		return err
	})
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
	case isUniqueViolation(err):
		writeError(w, http.StatusConflict, "game_name_taken", "a game with that name already exists")
	case err != nil:
		writeInternal(w, r, err)
	case len(fields) > 0:
		writeValidation(w, fields)
	default:
		var failed bool
		if updated.Image != old.Image { // only a new picture is downloaded: other edits stay quick
			extendWriteDeadline(w, downloadImageTimeout+5*time.Second)
			failed = s.storeGameImage(r.Context(), &updated)
			s.removeIfUnused(r.Context(), old.ImageFile)
		}
		out := toGameJSON(updated, stats, ratings)
		out.ImageDownloadFailed = failed
		writeJSON(w, http.StatusOK, out)
	}
}

var errGameHasSessions = errors.New("game has sessions")

// deleteGame deletes a game that has never been played (R3). Games with
// sessions can only be archived. Ratings left over after their sessions were
// deleted (R7) are removed with the game.
func (s *server) deleteGame(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
		return
	}
	var imageFile sql.NullString
	err := s.inTx(r.Context(), func(q *sqlc.Queries) error {
		g, err := q.GetGame(r.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		} else if err != nil {
			return err
		}
		imageFile = g.ImageFile
		n, err := q.CountGameSessions(r.Context(), id)
		if err != nil {
			return err
		}
		if n > 0 {
			return errGameHasSessions
		}
		if err := q.DeleteGameRatings(r.Context(), id); err != nil {
			return err
		}
		return q.DeleteGame(r.Context(), id)
	})
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
	case errors.Is(err, errGameHasSessions):
		writeError(w, http.StatusConflict, "game_has_sessions", "games with sessions can be archived but not deleted")
	case err != nil:
		writeInternal(w, r, err)
	default:
		s.removeIfUnused(r.Context(), imageFile)
		w.WriteHeader(http.StatusNoContent)
	}
}

// listGameLabels returns the distinct labels containing q (case-insensitive),
// for the labels autocomplete (R8).
func (s *server) listGameLabels(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	spellings, err := labelSpellings(r, s.q, 0)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	out := make([]string, 0, len(spellings))
	for lower, l := range spellings {
		if strings.Contains(lower, q) {
			out = append(out, l)
		}
	}
	coll := collate.New(language.Und, collate.IgnoreCase)
	slices.SortFunc(out, coll.CompareString)
	writeJSON(w, http.StatusOK, out)
}

// fetchImageTimeout bounds fetching one picture; it outlasts the server's WriteTimeout.
const fetchImageTimeout = 90 * time.Second

// findImage is replaced in tests, so they do not reach the real websites.
// shortcut: a package-level test hook, so tests that swap it must not call t.Parallel(); move it onto server if they ever do.
var findImage = scrape.ImageURL

// fetchGameImage sets a game's picture from its page on a supported website
// (BoardGameGeek, Zacatrus, Board Game Arena), found in its link or online game URL.
// A BGG page wins; otherwise the other sites are tried in that order, each only
// while its "Fetch metadata if possible" setting is on. Pages behind a Cloudflare
// challenge are read through FlareSolverr: the admin setting, else FLARESOLVERR_URL.
// With the BGG API enabled and a key set in the admin settings, BGG pictures come from its API.
func (s *server) fetchGameImage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
		return
	}
	g, err := s.q.GetGame(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	links, code, err := s.fetchLinks(r.Context(), g)
	switch {
	case err != nil:
		writeInternal(w, r, err)
		return
	case code == "game_has_no_link":
		writeError(w, http.StatusConflict, code, "the game has no link")
		return
	case code == "unsupported_site":
		writeError(w, http.StatusUnprocessableEntity, code, "pictures cannot be fetched from this website")
		return
	case code == "fetch_disabled":
		writeError(w, http.StatusUnprocessableEntity, code, "fetching from this website is turned off in the admin settings")
		return
	}
	fsURL, err := getSetting(r.Context(), s.q, settingFlareSolverrURL)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	bggKey, err := s.bggAPIKey(r.Context())
	if err != nil {
		writeInternal(w, r, err)
		return
	}

	extendWriteDeadline(w, fetchImageTimeout+downloadImageTimeout+5*time.Second)
	ctx, cancel := context.WithTimeout(r.Context(), fetchImageTimeout)
	defer cancel()
	var image string
	challenged := false
	for _, link := range links {
		img, err := findImage(ctx, link, cmp.Or(fsURL, s.flareSolverrURL), bggKey)
		if err == nil && !validFetchedImage(img) {
			err = errors.New("invalid picture URL " + img)
		}
		if err == nil {
			image = img
			break
		}
		challenged = challenged || errors.Is(err, scrape.ErrChallenge)
		slog.Warn("fetch game image", "game_id", id, "link", link, "err", err)
	}
	switch {
	case image == "" && challenged:
		writeError(w, http.StatusServiceUnavailable, "image_fetch_unavailable", "the website needs FlareSolverr: set its URL in the admin settings or FLARESOLVERR_URL")
		return
	case image == "":
		writeError(w, http.StatusBadGateway, "image_fetch_failed", "could not get the picture from the website")
		return
	}
	img := sql.NullString{String: image, Valid: true}
	n, err := s.q.SetGameImage(r.Context(), sqlc.SetGameImageParams{Image: img, ID: id, Link: g.Link, OnlineGameUrl: g.OnlineGameUrl})
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	if n == 0 { // edited or deleted while fetching: keep what the user did
		writeError(w, http.StatusConflict, "game_changed", "the game changed while its picture was being fetched")
		return
	}
	oldFile := g.ImageFile
	g.Image, g.ImageFile = img, sql.NullString{} // as SetGameImage left it
	s.storeGameImage(r.Context(), &g)            // a failed download still leaves the fetched external picture
	s.removeIfUnused(r.Context(), oldFile)       // after storing: the same picture keeps its file
	writeJSON(w, http.StatusOK, map[string]*string{"image": imageURL(g.Image, g.ImageFile)})
}

// fetchLinks returns the game's links to fetch its picture from, in order, or the
// error code saying why there are none. Only known sites are ever requested.
func (s *server) fetchLinks(ctx context.Context, g sqlc.Game) (links []string, code string, err error) {
	var all []string
	for _, l := range []sql.NullString{g.Link, g.OnlineGameUrl} {
		if l.Valid {
			all = append(all, l.String)
		}
	}
	if len(all) == 0 {
		return nil, "game_has_no_link", nil
	}
	if bgg := bggLink(g); bgg != "" {
		return []string{bgg}, "", nil
	}
	supported := false
	for _, l := range all {
		src := scrape.Source(l)
		if src == "" {
			continue
		}
		supported = true
		on, err := s.fetchMetadataOn(ctx, src)
		if err != nil {
			return nil, "", err
		}
		if on {
			links = append(links, l)
		}
	}
	switch {
	case !supported:
		return nil, "unsupported_site", nil
	case len(links) == 0:
		return nil, "fetch_disabled", nil
	}
	return links, "", nil
}

// bggLink returns the game's first link to BoardGameGeek, or "".
func bggLink(g sqlc.Game) string {
	for _, l := range []sql.NullString{g.Link, g.OnlineGameUrl} {
		if l.Valid && scrape.Source(l.String) == scrape.SourceBGG {
			return l.String
		}
	}
	return ""
}

// fetchMetadataOn reports whether pictures may be fetched from source: on unless turned off.
func (s *server) fetchMetadataOn(ctx context.Context, source string) (bool, error) {
	v, err := getSetting(ctx, s.q, fetchMetadataSetting(source))
	return v != "false", err
}

// bggAPIKey returns the BGG API key, or "" when the API is disabled: the key is kept while disabled.
func (s *server) bggAPIKey(ctx context.Context) (string, error) {
	enabled, err := getSetting(ctx, s.q, settingBGGEnabled)
	if err != nil || enabled != "true" {
		return "", err
	}
	return getSetting(ctx, s.q, settingBGGAPIKey)
}

// validFetchedImage applies the checks of a typed-in picture (R9), or the game could no longer be saved.
func validFetchedImage(image string) bool {
	return utf8.RuneCountInString(image) <= maxLinkLen && isHTTPSURL(image)
}

// autoFetchImageTimeout keeps the fetch within the server's 15s WriteTimeout.
const autoFetchImageTimeout = 10 * time.Second

// autoFetchImage sets a new game's picture from the BGG API when the API is enabled
// with a key, a link is a BGG game page and no picture was given. Failures only
// log: the game is already created, and its picture can still be fetched by hand.
func (s *server) autoFetchImage(r *http.Request, g sqlc.Game) sqlc.Game {
	link := bggLink(g)
	if g.Image.Valid || !scrape.IsBGGThing(link) {
		return g
	}
	key, err := s.bggAPIKey(r.Context())
	if err != nil || key == "" {
		if err != nil {
			slog.Warn("auto fetch game image: read settings", "err", err)
		}
		return g
	}
	ctx, cancel := context.WithTimeout(r.Context(), autoFetchImageTimeout)
	defer cancel()
	image, err := findImage(ctx, link, "", key) // with a key, BGG game pages go through the API: no FlareSolverr
	if err == nil && !validFetchedImage(image) {
		err = errors.New("invalid picture URL " + image)
	}
	if err != nil {
		slog.Warn("auto fetch game image", "game_id", g.ID, "link", link, "err", err)
		return g
	}
	img := sql.NullString{String: image, Valid: true}
	if n, err := s.q.SetGameImage(r.Context(), sqlc.SetGameImageParams{Image: img, ID: g.ID, Link: g.Link, OnlineGameUrl: g.OnlineGameUrl}); err != nil || n == 0 {
		slog.Warn("auto fetch game image: save", "game_id", g.ID, "err", err)
		return g
	}
	g.Image = img
	return g
}

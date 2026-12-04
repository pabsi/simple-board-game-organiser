package api

import (
	"cmp"
	"net/http"
	"slices"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// statsListLen is how many games each dashboard list shows.
const statsListLen = 5

type favoriteJSON struct {
	GameID int64   `json:"game_id"`
	Name   string  `json:"name"`
	Image  *string `json:"image"`
	Stars  int64   `json:"stars"`
}

type memberFavoritesJSON struct {
	MemberID int64          `json:"member_id"`
	Name     string         `json:"name"`
	Color    *string        `json:"color"`
	Games    []favoriteJSON `json:"games"`
}

type statsJSON struct {
	// Totals count all sessions, including those of archived games.
	Sessions     int64 `json:"sessions"`
	TotalMinutes int64 `json:"total_minutes"`
	ActiveGames  int   `json:"active_games"`
	// The game lists only include active games.
	MostPlayed          []gameJSON            `json:"most_played"`
	TopRated            []gameJSON            `json:"top_rated"`
	LeastRecentlyPlayed []gameJSON            `json:"least_recently_played"`
	MemberFavorites     []memberFavoritesJSON `json:"member_favorites"`
}

// getStats returns the dashboard figures (PLAN.md §1): totals, most played,
// top rated, least recently played (never played first) and each active
// member's top 3 favourites (rated 4 or 5 stars).
func (s *server) getStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	games, err := s.q.ListGames(ctx)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	plays, err := s.gameStats(r)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	ratings, err := s.ratingStats(r)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	total, err := s.q.TotalPlay(ctx)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	members, err := s.q.ListMembers(ctx)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	memberRatings, err := s.q.ActiveMemberRatings(ctx)
	if err != nil {
		writeInternal(w, r, err)
		return
	}

	var active []gameRow
	for _, g := range games {
		if !g.ArchivedAt.Valid {
			active = append(active, gameRow{g, plays[g.ID], ratings[g.ID]})
		}
	}
	coll := collate.New(language.Und, collate.IgnoreCase)
	// top sorts a copy of active by key (ties by name), keeps rows passing
	// keep, and returns the first statsListLen.
	top := func(keep func(gameRow) bool, key func(a, b gameRow) int) []gameJSON {
		rows := slices.Clone(active)
		rows = slices.DeleteFunc(rows, func(g gameRow) bool { return !keep(g) })
		slices.SortFunc(rows, func(a, b gameRow) int { return cmp.Or(key(a, b), coll.CompareString(a.Name, b.Name)) })
		out := make([]gameJSON, 0, statsListLen)
		for _, g := range rows[:min(len(rows), statsListLen)] {
			out = append(out, toGameJSON(g.Game, g.gameStats, g.ratings))
		}
		return out
	}

	out := statsJSON{
		Sessions:     total.Sessions,
		TotalMinutes: total.Minutes,
		ActiveGames:  len(active),
		MostPlayed: top(func(g gameRow) bool { return g.sessions > 0 },
			func(a, b gameRow) int { return cmp.Compare(b.sessions, a.sessions) }),
		TopRated: top(func(g gameRow) bool { return g.ratings.count > 0 },
			func(a, b gameRow) int {
				return cmp.Or(cmp.Compare(b.ratings.avg, a.ratings.avg), cmp.Compare(b.ratings.count, a.ratings.count))
			}),
		// "" (never played) sorts before any date, so never-played games come first.
		LeastRecentlyPlayed: top(func(gameRow) bool { return true },
			func(a, b gameRow) int { return cmp.Compare(a.lastPlayed, b.lastPlayed) }),
		MemberFavorites: []memberFavoritesJSON{},
	}

	favorites := map[int64][]favoriteJSON{}
	for _, mr := range memberRatings {
		if len(favorites[mr.MemberID]) < 3 {
			favorites[mr.MemberID] = append(favorites[mr.MemberID], favoriteJSON{GameID: mr.GameID, Name: mr.GameName, Image: stringPtr(mr.GameImage), Stars: mr.Stars})
		}
	}
	for _, m := range members { // already ordered by name
		if m.ArchivedAt.Valid {
			continue
		}
		fav := favorites[m.ID]
		if fav == nil {
			continue // only members with at least one favourite are listed
		}
		out.MemberFavorites = append(out.MemberFavorites, memberFavoritesJSON{MemberID: m.ID, Name: m.Name, Color: stringPtr(m.Color), Games: fav})
	}
	writeJSON(w, http.StatusOK, out)
}

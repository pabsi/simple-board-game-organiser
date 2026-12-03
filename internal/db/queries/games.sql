-- name: ListGames :many
SELECT * FROM games ORDER BY name;

-- name: GetGame :one
SELECT * FROM games WHERE id = ?;

-- name: CreateGame :one
INSERT INTO games (name, type, min_players, max_players, est_minutes, year, is_coop, portable, bgg_link, notes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateGame :one
UPDATE games
SET name = ?, type = ?, min_players = ?, max_players = ?, est_minutes = ?, year = ?,
    is_coop = ?, portable = ?, bgg_link = ?, notes = ?, archived_at = ?
WHERE id = ?
RETURNING *;

-- name: DeleteGame :exec
DELETE FROM games WHERE id = ?;

-- name: DeleteGameRatings :exec
DELETE FROM ratings WHERE game_id = ?;

-- name: CountGameSessions :one
SELECT COUNT(*) FROM sessions WHERE game_id = ?;

-- name: GameSessionStats :many
SELECT game_id, COUNT(*) AS session_count, CAST(COALESCE(MAX(played_on), '') AS TEXT) AS last_played_on
FROM sessions
GROUP BY game_id;

-- name: GetGameSessionStats :one
SELECT COUNT(*) AS session_count, CAST(COALESCE(MAX(played_on), '') AS TEXT) AS last_played_on
FROM sessions
WHERE game_id = ?;

-- name: ListGameTypes :many
-- DISTINCT uses the column's NOCASE collation, so case variants collapse.
SELECT DISTINCT type FROM games WHERE type IS NOT NULL ORDER BY type;

-- name: FindGameType :one
-- R8: the existing spelling of a type on another game, matched case-insensitively.
SELECT type FROM games WHERE type = sqlc.arg(type) AND id != sqlc.arg(exclude_id) LIMIT 1;

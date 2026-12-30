-- name: ListGames :many
SELECT * FROM games ORDER BY name;

-- name: GetGame :one
SELECT * FROM games WHERE id = ?;

-- name: CreateGame :one
INSERT INTO games (name, labels, min_players, max_players, est_minutes, link, online_game_url, image, notes, owned_by)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateGame :one
UPDATE games
SET name = ?, labels = ?, min_players = ?, max_players = ?, est_minutes = ?,
    link = ?, online_game_url = ?, image = ?, image_file = ?, notes = ?, owned_by = ?, archived_at = ?
WHERE id = ?
RETURNING *;

-- name: SetGameImage :execrows
-- Only while the links are the ones the picture was fetched from. A new picture drops the local copy.
UPDATE games SET image = ?, image_file = NULL WHERE id = ? AND link IS ? AND online_game_url IS ?;

-- name: SetGameImageFile :execrows
-- Only while the picture is still the one downloaded.
UPDATE games SET image_file = ? WHERE id = ? AND image IS ?;

-- name: CountGamesWithImageFile :one
SELECT COUNT(*) FROM games WHERE image_file = ?;

-- name: ListGameImageFiles :many
SELECT DISTINCT image_file FROM games WHERE image_file IS NOT NULL;

-- name: ClearGameImageFile :exec
UPDATE games SET image_file = NULL WHERE image_file = ?;

-- name: ClearAllGameImageFiles :exec
UPDATE games SET image_file = NULL WHERE image_file IS NOT NULL;

-- name: DeleteGame :exec
DELETE FROM games WHERE id = ?;

-- name: DeleteGameRatings :exec
DELETE FROM ratings WHERE game_id = ?;

-- name: CountGameSessions :one
SELECT COUNT(*) FROM sessions WHERE game_id = ?;

-- name: GameSessionStats :many
-- Played sessions only: scheduled ones (future dates, R13) do not count.
SELECT game_id, COUNT(*) AS session_count, CAST(COALESCE(MAX(played_on), '') AS TEXT) AS last_played_on,
       CAST(COALESCE(ROUND(AVG(duration_minutes)), 0) AS INTEGER) AS avg_minutes
FROM sessions
WHERE played_on <= date('now')
GROUP BY game_id;

-- name: GetGameSessionStats :one
-- Played sessions only (R13).
SELECT COUNT(*) AS session_count, CAST(COALESCE(MAX(played_on), '') AS TEXT) AS last_played_on,
       CAST(COALESCE(ROUND(AVG(duration_minutes)), 0) AS INTEGER) AS avg_minutes
FROM sessions
WHERE game_id = ? AND played_on <= date('now');

-- name: ListGameLabels :many
-- The labels of every game except exclude_id (R8), comma-separated.
SELECT labels FROM games WHERE labels IS NOT NULL AND id != sqlc.arg(exclude_id);

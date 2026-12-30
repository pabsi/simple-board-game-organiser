-- name: ListSessions :many
-- Newest first. Every filter is optional (NULL = no filter).
SELECT s.*, g.name AS game_name, g.image AS game_image, g.image_file AS game_image_file
FROM sessions s
JOIN games g ON g.id = s.game_id
WHERE (CAST(sqlc.narg(game_id) AS INTEGER) IS NULL OR s.game_id = sqlc.narg(game_id))
  AND (CAST(sqlc.narg(from_date) AS TEXT) IS NULL OR s.played_on >= sqlc.narg(from_date))
  AND (CAST(sqlc.narg(to_date) AS TEXT) IS NULL OR s.played_on <= sqlc.narg(to_date))
  AND (CAST(sqlc.narg(member_id) AS INTEGER) IS NULL OR EXISTS (
    SELECT 1 FROM session_players sp WHERE sp.session_id = s.id AND sp.member_id = sqlc.narg(member_id)
  ))
ORDER BY s.played_on DESC, s.id DESC;

-- name: GetSession :one
SELECT s.*, g.name AS game_name, g.image AS game_image, g.image_file AS game_image_file
FROM sessions s
JOIN games g ON g.id = s.game_id
WHERE s.id = ?;

-- name: CreateSession :one
INSERT INTO sessions (game_id, played_on, duration_minutes, notes)
VALUES (?, ?, ?, ?)
RETURNING id;

-- name: UpdateSession :exec
UPDATE sessions
SET game_id = ?, played_on = ?, duration_minutes = ?, notes = ?
WHERE id = ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = ?;

-- name: ListAllSessionPlayers :many
SELECT sp.session_id, sp.won, m.id, m.name, m.color, m.archived_at
FROM session_players sp
JOIN members m ON m.id = sp.member_id
ORDER BY sp.won DESC, m.name;

-- name: ListSessionPlayers :many
SELECT sp.session_id, sp.won, m.id, m.name, m.color, m.archived_at
FROM session_players sp
JOIN members m ON m.id = sp.member_id
WHERE sp.session_id = ?
ORDER BY sp.won DESC, m.name;

-- name: AddSessionPlayer :exec
INSERT INTO session_players (session_id, member_id, won) VALUES (?, ?, ?);

-- name: DeleteSessionPlayers :exec
DELETE FROM session_players WHERE session_id = ?;

-- name: Scoreboard :many
-- R12: per member, sessions won and sessions played that have at least one
-- winner (sessions without a winner do not count). Best first. Played sessions only (R13).
SELECT m.id, m.name, m.color, m.archived_at,
       CAST(SUM(sp.won) AS INTEGER) AS wins, COUNT(*) AS plays
FROM session_players sp
JOIN members m ON m.id = sp.member_id
JOIN sessions s ON s.id = sp.session_id
WHERE s.played_on <= date('now') AND EXISTS (SELECT 1 FROM session_players w WHERE w.session_id = sp.session_id AND w.won = 1)
GROUP BY m.id
ORDER BY wins DESC, CAST(SUM(sp.won) AS REAL) / COUNT(*) DESC, m.name;

-- name: ScoreboardTopGames :many
-- R12: per member, the game(s) they have won most often; ties return each game. Played sessions only (R13).
WITH per_game AS (
  SELECT sp.member_id, s.game_id, COUNT(*) AS wins
  FROM session_players sp
  JOIN sessions s ON s.id = sp.session_id
  WHERE sp.won = 1 AND s.played_on <= date('now')
  GROUP BY sp.member_id, s.game_id
)
SELECT pg.member_id, g.id AS game_id, g.name AS game_name, g.image AS game_image, g.image_file AS game_image_file
FROM per_game pg
JOIN games g ON g.id = pg.game_id
WHERE pg.wins = (SELECT MAX(o.wins) FROM per_game o WHERE o.member_id = pg.member_id)
ORDER BY pg.member_id, g.name;

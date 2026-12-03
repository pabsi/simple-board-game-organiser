-- name: ListSessions :many
-- Newest first. Every filter is optional (NULL = no filter).
SELECT s.*, g.name AS game_name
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
SELECT s.*, g.name AS game_name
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
SELECT sp.session_id, m.id, m.name, m.color, m.archived_at
FROM session_players sp
JOIN members m ON m.id = sp.member_id
ORDER BY m.name;

-- name: ListSessionPlayers :many
SELECT sp.session_id, m.id, m.name, m.color, m.archived_at
FROM session_players sp
JOIN members m ON m.id = sp.member_id
WHERE sp.session_id = ?
ORDER BY m.name;

-- name: AddSessionPlayer :exec
INSERT INTO session_players (session_id, member_id) VALUES (?, ?);

-- name: DeleteSessionPlayers :exec
DELETE FROM session_players WHERE session_id = ?;

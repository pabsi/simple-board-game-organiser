-- name: GameRatingStats :many
SELECT game_id, CAST(AVG(stars) AS REAL) AS avg_stars, COUNT(*) AS rating_count
FROM ratings
GROUP BY game_id;

-- name: GameRatingStatsFor :many
-- Zero or one row.
SELECT game_id, CAST(AVG(stars) AS REAL) AS avg_stars, COUNT(*) AS rating_count
FROM ratings
WHERE game_id = ?
GROUP BY game_id;

-- name: ListGameRaters :many
-- Members who played the game or rated it (a rating can outlive its sessions, R7).
SELECT
  m.id, m.name, m.color, m.archived_at,
  CAST((
    SELECT COUNT(*) FROM session_players sp JOIN sessions s ON s.id = sp.session_id
    WHERE sp.member_id = m.id AND s.game_id = sqlc.arg(game_id)
  ) AS INTEGER) AS plays,
  r.stars, r.updated_at
FROM members m
LEFT JOIN ratings r ON r.member_id = m.id AND r.game_id = sqlc.arg(game_id)
WHERE r.member_id IS NOT NULL OR EXISTS (
  SELECT 1 FROM session_players sp JOIN sessions s ON s.id = sp.session_id
  WHERE sp.member_id = m.id AND s.game_id = sqlc.arg(game_id)
)
ORDER BY m.name;

-- name: CountMemberPlays :one
SELECT COUNT(*)
FROM session_players sp
JOIN sessions s ON s.id = sp.session_id
WHERE sp.member_id = ? AND s.game_id = ?;

-- name: UpsertRating :one
INSERT INTO ratings (member_id, game_id, stars) VALUES (?, ?, ?)
ON CONFLICT (member_id, game_id) DO UPDATE
SET stars = excluded.stars, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
RETURNING *;

-- name: DeleteRating :execrows
DELETE FROM ratings WHERE member_id = ? AND game_id = ?;

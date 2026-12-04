-- name: TotalPlay :one
SELECT COUNT(*) AS sessions, CAST(COALESCE(SUM(duration_minutes), 0) AS INTEGER) AS minutes
FROM sessions;

-- name: ActiveMemberRatings :many
-- Favourites are 4-5 star ratings, best first per member; ties go to the most recently rated.
SELECT m.id AS member_id, m.name AS member_name, m.color, g.id AS game_id, g.name AS game_name, g.image AS game_image, r.stars
FROM ratings r
JOIN members m ON m.id = r.member_id
JOIN games g ON g.id = r.game_id
WHERE m.archived_at IS NULL AND g.archived_at IS NULL AND r.stars >= 4
ORDER BY m.id, r.stars DESC, r.updated_at DESC;

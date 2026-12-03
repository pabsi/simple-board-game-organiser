-- name: ListMembers :many
SELECT * FROM members ORDER BY name;

-- name: GetMember :one
SELECT * FROM members WHERE id = ?;

-- name: CreateMember :one
INSERT INTO members (name, color) VALUES (?, ?)
RETURNING *;

-- name: UpdateMember :one
UPDATE members
SET name = ?, color = ?, archived_at = ?
WHERE id = ?
RETURNING *;

-- name: CountActiveMembers :one
SELECT COUNT(*) FROM members WHERE archived_at IS NULL;

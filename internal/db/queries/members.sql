-- name: ListMembers :many
SELECT * FROM members ORDER BY name;

-- name: GetMember :one
SELECT * FROM members WHERE id = ?;

-- name: CreateMember :one
INSERT INTO members (name, color, family_member) VALUES (?, ?, ?)
RETURNING *;

-- name: UpdateMember :one
UPDATE members
SET name = ?, color = ?, archived_at = ?, family_member = ?
WHERE id = ?
RETURNING *;

-- name: DeleteMember :exec
DELETE FROM members WHERE id = ?;

-- name: CountActiveMembers :one
SELECT COUNT(*) FROM members WHERE archived_at IS NULL;

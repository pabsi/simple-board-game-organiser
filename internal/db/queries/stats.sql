-- name: TotalPlay :one
SELECT COUNT(*) AS sessions, CAST(COALESCE(SUM(duration_minutes), 0) AS INTEGER) AS minutes
FROM sessions;

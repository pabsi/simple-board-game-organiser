-- Games no longer record when they were added.

-- +goose Up
ALTER TABLE games DROP COLUMN created_at;

-- +goose Down
-- The dates themselves are gone: existing games get the rollback time. SQLite cannot add a column
-- with a non-constant default, so games created after the rollback get 1970-01-01.
ALTER TABLE games ADD COLUMN created_at TEXT NOT NULL DEFAULT '1970-01-01T00:00:00Z';
UPDATE games SET created_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now');

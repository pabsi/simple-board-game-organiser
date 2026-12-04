-- Games no longer record their publication year.

-- +goose Up
ALTER TABLE games DROP COLUMN year;

-- +goose Down
-- The years themselves are gone: the column comes back empty.
ALTER TABLE games ADD COLUMN year INTEGER;

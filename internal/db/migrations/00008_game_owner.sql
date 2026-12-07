-- Games can belong to another member (games the group plays but you do not own); NULL means you own it.

-- +goose Up
ALTER TABLE games ADD COLUMN owned_by INTEGER REFERENCES members (id) ON DELETE RESTRICT;

-- +goose Down
ALTER TABLE games DROP COLUMN owned_by;

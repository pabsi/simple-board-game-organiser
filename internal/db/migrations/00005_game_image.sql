-- Games can show a picture: a remote https URL, usually the BoardGameGeek cover.

-- +goose Up
ALTER TABLE games ADD COLUMN image TEXT;

-- +goose Down
ALTER TABLE games DROP COLUMN image;

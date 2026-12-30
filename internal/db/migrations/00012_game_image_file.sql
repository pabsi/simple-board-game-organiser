-- A game's picture downloaded and served by the app: the file name in the images
-- directory ("<sha256>.jpg" or ".png"). image keeps the URL it was downloaded from.

-- +goose Up
ALTER TABLE games ADD COLUMN image_file TEXT;

-- +goose Down
ALTER TABLE games DROP COLUMN image_file;

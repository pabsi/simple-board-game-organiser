-- Where the game can be played online, e.g. its Board Game Arena page.

-- +goose Up
ALTER TABLE games ADD COLUMN online_game_url TEXT;

-- +goose Down
ALTER TABLE games DROP COLUMN online_game_url;

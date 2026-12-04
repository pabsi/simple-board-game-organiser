-- Game "type" becomes "labels": several per game, stored comma-separated
-- ("Deck building, Co-op"). Existing types become each game's first label.

-- +goose Up
DROP INDEX games_type_idx;
ALTER TABLE games RENAME COLUMN type TO labels;

-- +goose Down
ALTER TABLE games RENAME COLUMN labels TO type;
CREATE INDEX games_type_idx ON games (type);

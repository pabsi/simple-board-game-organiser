-- A game's link may point to any website (BoardGameGeek, a shop such as Zacatrus, …), not only BGG.

-- +goose Up
ALTER TABLE games RENAME COLUMN bgg_link TO link;

-- +goose Down
ALTER TABLE games RENAME COLUMN link TO bgg_link;

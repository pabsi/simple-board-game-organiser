-- Session winners (R12): a flag on each player, so a winner is always one of
-- the session's players. Existing sessions start with no winners.

-- +goose Up
ALTER TABLE session_players ADD COLUMN won INTEGER NOT NULL DEFAULT 0 CHECK (won IN (0, 1));

-- +goose Down
ALTER TABLE session_players DROP COLUMN won;

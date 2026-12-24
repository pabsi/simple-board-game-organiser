-- Family members are listed apart from the other players.

-- +goose Up
ALTER TABLE members ADD COLUMN family_member INTEGER NOT NULL DEFAULT 0 CHECK (family_member IN (0, 1));

-- +goose Down
ALTER TABLE members DROP COLUMN family_member;

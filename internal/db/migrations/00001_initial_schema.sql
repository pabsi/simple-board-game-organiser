-- Initial schema. See PLAN.md §4 (data model) and §5 (business rules).
-- Timestamps are UTC RFC 3339 text (R11); booleans are 0/1 integers.

-- +goose Up
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
) STRICT;

CREATE TABLE members (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK (length(trim(name)) > 0),
  color       TEXT,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
  archived_at TEXT
) STRICT;

CREATE TABLE games (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK (length(trim(name)) > 0),
  type        TEXT COLLATE NOCASE,
  min_players INTEGER CHECK (min_players >= 1),
  max_players INTEGER CHECK (max_players >= min_players),
  est_minutes INTEGER CHECK (est_minutes > 0),
  year        INTEGER,
  is_coop     INTEGER NOT NULL DEFAULT 0 CHECK (is_coop IN (0, 1)),
  portable    INTEGER NOT NULL DEFAULT 0 CHECK (portable IN (0, 1)),
  bgg_link    TEXT,
  notes       TEXT,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
  archived_at TEXT
) STRICT;

CREATE INDEX games_type_idx ON games (type);

CREATE TABLE sessions (
  id               INTEGER PRIMARY KEY,
  game_id          INTEGER NOT NULL REFERENCES games (id) ON DELETE RESTRICT,
  -- IS (not =): date() returns NULL for invalid input and a NULL CHECK passes.
  played_on        TEXT NOT NULL CHECK (date(played_on) IS played_on),
  duration_minutes INTEGER NOT NULL CHECK (duration_minutes > 0),
  notes            TEXT,
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
) STRICT;

CREATE INDEX sessions_game_played_on_idx ON sessions (game_id, played_on);

CREATE TABLE session_players (
  session_id INTEGER NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  member_id  INTEGER NOT NULL REFERENCES members (id) ON DELETE RESTRICT,
  PRIMARY KEY (session_id, member_id)
) STRICT;

CREATE INDEX session_players_member_idx ON session_players (member_id);

CREATE TABLE ratings (
  member_id  INTEGER NOT NULL REFERENCES members (id) ON DELETE RESTRICT,
  game_id    INTEGER NOT NULL REFERENCES games (id) ON DELETE RESTRICT,
  stars      INTEGER NOT NULL CHECK (stars BETWEEN 1 AND 5),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
  PRIMARY KEY (member_id, game_id)
) STRICT;

-- R5 backstop: a member may only rate a game they have played. The API checks
-- this first and returns 409 rating_requires_play; these triggers guard
-- against writes that bypass the API. A CHECK constraint cannot contain a
-- subquery (https://www.sqlite.org/lang_createtable.html).
-- +goose StatementBegin
CREATE TRIGGER ratings_require_play_insert
BEFORE INSERT ON ratings
WHEN NOT EXISTS (
  SELECT 1
  FROM session_players sp
  JOIN sessions s ON s.id = sp.session_id
  WHERE sp.member_id = NEW.member_id AND s.game_id = NEW.game_id
)
BEGIN
  SELECT RAISE(ABORT, 'rating_requires_play');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ratings_require_play_update
BEFORE UPDATE OF member_id, game_id ON ratings
WHEN NOT EXISTS (
  SELECT 1
  FROM session_players sp
  JOIN sessions s ON s.id = sp.session_id
  WHERE sp.member_id = NEW.member_id AND s.game_id = NEW.game_id
)
BEGIN
  SELECT RAISE(ABORT, 'rating_requires_play');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER ratings_require_play_update;
DROP TRIGGER ratings_require_play_insert;
DROP TABLE ratings;
DROP TABLE session_players;
DROP TABLE sessions;
DROP TABLE games;
DROP TABLE members;
DROP TABLE settings;

-- Co-op and portable become labels (Cooperativo, Portátil): games keep them as labels, and the flags go.
-- A game that already has the label (any ASCII case) does not get it twice.

-- +goose Up
UPDATE games SET labels = CASE WHEN labels IS NULL THEN 'Cooperativo' ELSE labels || ', Cooperativo' END
WHERE is_coop = 1 AND ', ' || COALESCE(labels, '') || ', ' NOT LIKE '%, Cooperativo, %';
UPDATE games SET labels = CASE WHEN labels IS NULL THEN 'Portátil' ELSE labels || ', Portátil' END
WHERE portable = 1 AND ', ' || COALESCE(labels, '') || ', ' NOT LIKE '%, Portátil, %';
ALTER TABLE games DROP COLUMN is_coop;
ALTER TABLE games DROP COLUMN portable;

-- +goose Down
-- The flags come back from the labels, which are kept.
ALTER TABLE games ADD COLUMN is_coop INTEGER NOT NULL DEFAULT 0 CHECK (is_coop IN (0, 1));
ALTER TABLE games ADD COLUMN portable INTEGER NOT NULL DEFAULT 0 CHECK (portable IN (0, 1));
UPDATE games SET is_coop = 1 WHERE ', ' || labels || ', ' LIKE '%, Cooperativo, %';
UPDATE games SET portable = 1 WHERE ', ' || labels || ', ' LIKE '%, Portátil, %';

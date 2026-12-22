-- +goose Up
-- id is the identity of a connector: a name is given again after a removal, and a write says by the identity which
-- connector it was begun for. The secrets of a connector are named by it. A connector kept before this column has its
-- name as its identity, the name its secrets are sealed under; a connector kept after has a random UUID, which is
-- never a connector's name, of at most 24 characters.
ALTER TABLE connectors ADD COLUMN id text;
UPDATE connectors SET id = name WHERE id IS NULL;
ALTER TABLE connectors
    ALTER COLUMN id SET NOT NULL,
    ALTER COLUMN id SET DEFAULT gen_random_uuid()::text,
    ADD UNIQUE (id);

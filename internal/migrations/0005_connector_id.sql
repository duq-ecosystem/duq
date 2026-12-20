-- +goose Up
-- The identity of a kept connector, given once when it is kept, so that what outlives one read of a connector (a
-- session, a renewal, a sign-in, an approved call) and its secrets are bound to it, not to a name that a connector
-- kept later may take again. A connector kept by an earlier version is identified by its name.
ALTER TABLE connectors ADD COLUMN id text;
UPDATE connectors SET id = name;
ALTER TABLE connectors ALTER COLUMN id SET NOT NULL;
ALTER TABLE connectors ADD CONSTRAINT connectors_id_key UNIQUE (id);

-- +goose Down
ALTER TABLE connectors DROP COLUMN id;

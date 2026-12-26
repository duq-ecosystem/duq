-- +goose Up
ALTER TABLE nodes ADD COLUMN IF NOT EXISTS id uuid NOT NULL DEFAULT gen_random_uuid();
CREATE UNIQUE INDEX IF NOT EXISTS nodes_id_idx ON nodes (id);
ALTER TABLE nodes ADD COLUMN IF NOT EXISTS description text NOT NULL DEFAULT '';

ALTER TABLE node_invites ADD COLUMN IF NOT EXISTS id uuid NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE node_invites ADD COLUMN IF NOT EXISTS description text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE node_invites DROP COLUMN IF EXISTS description;
ALTER TABLE node_invites DROP COLUMN IF EXISTS id;
DROP INDEX IF EXISTS nodes_id_idx;
ALTER TABLE nodes DROP COLUMN IF EXISTS description;
ALTER TABLE nodes DROP COLUMN IF EXISTS id;

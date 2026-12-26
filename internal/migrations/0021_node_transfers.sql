-- +goose Up
CREATE TABLE IF NOT EXISTS node_transfers (
  id TEXT PRIMARY KEY,
  source_node TEXT NOT NULL,
  source_path TEXT NOT NULL,
  dest_node TEXT NOT NULL,
  dest_path TEXT NOT NULL,
  overwrite BOOLEAN NOT NULL DEFAULT FALSE,
  recursive BOOLEAN NOT NULL DEFAULT FALSE,
  state TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS node_transfers;

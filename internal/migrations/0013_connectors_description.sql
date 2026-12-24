-- +goose Up
-- Human-readable description of the connector, populated from the catalog when connected.
ALTER TABLE connectors ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';

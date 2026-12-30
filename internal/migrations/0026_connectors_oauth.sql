-- +goose Up
ALTER TABLE connectors ADD COLUMN IF NOT EXISTS oauth json;

-- +goose Down
ALTER TABLE connectors DROP COLUMN IF EXISTS oauth;

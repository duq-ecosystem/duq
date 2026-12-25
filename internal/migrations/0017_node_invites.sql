-- +goose Up
CREATE TABLE IF NOT EXISTS node_invites (
    token_hash text        PRIMARY KEY,
    name       text        NOT NULL CHECK (name ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
    title      text        NOT NULL DEFAULT '',
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS voiceprint bytea NOT NULL DEFAULT '\x';

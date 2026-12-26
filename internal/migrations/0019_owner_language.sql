-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS language text NOT NULL DEFAULT '';

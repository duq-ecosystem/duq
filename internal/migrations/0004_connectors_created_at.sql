-- +goose Up
ALTER TABLE connectors DROP COLUMN created_at;

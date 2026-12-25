-- +goose Up
-- The tables of the isolated agents, which were removed from the core with their migration 12.
DROP TABLE IF EXISTS isolated_sessions, isolated_idempotency, isolated_usage;

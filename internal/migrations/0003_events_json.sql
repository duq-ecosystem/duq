-- +goose Up
-- events.data is json, not jsonb: it keeps the text the core wrote, and jsonb refuses the escape \u0000.
ALTER TABLE events ALTER COLUMN data TYPE json USING data::json;

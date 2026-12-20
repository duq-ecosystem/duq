-- +goose Up
-- The data of an event keeps its text as written: jsonb refuses the escape of a NUL character, and nothing reads
-- inside data.
ALTER TABLE events ALTER COLUMN data TYPE json USING data::json;

-- +goose Down
ALTER TABLE events ALTER COLUMN data TYPE jsonb USING data::jsonb;

-- +goose Up
-- Reading turns by their root seq looks up every child event by events.turn.
CREATE INDEX IF NOT EXISTS events_turn ON events (turn);

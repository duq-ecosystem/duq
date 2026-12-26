-- +goose Up
CREATE TABLE IF NOT EXISTS triggers (
    id             uuid        PRIMARY KEY DEFAULT uuidv7(),
    name           text        NOT NULL,
    prompt         text        NOT NULL,
    kind           text        NOT NULL CHECK (kind IN ('at', 'every', 'cron', 'event')),
    schedule       text        NOT NULL DEFAULT '',
    timezone       text        NOT NULL DEFAULT '',
    connector      text        NOT NULL DEFAULT '',
    uri            text        NOT NULL DEFAULT '',
    match_text     text        NOT NULL DEFAULT '',
    window_seconds integer     NOT NULL DEFAULT 0 CHECK (window_seconds >= 0),
    once           boolean     NOT NULL DEFAULT false,
    enabled        boolean     NOT NULL DEFAULT true,
    next_run_at    timestamptz,
    last_run_at    timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS triggers_due_idx ON triggers (next_run_at) WHERE enabled AND next_run_at IS NOT NULL;

-- +goose Up
CREATE TABLE IF NOT EXISTS skills (
    name            text        PRIMARY KEY,
    description     text        NOT NULL,
    content         text        NOT NULL,
    references_json jsonb       NOT NULL DEFAULT '{}'::jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS skills;

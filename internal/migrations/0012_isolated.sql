-- +goose Up
-- Isolated agents state, completely separate from the main agent's events, users, connectors, and nodes.
CREATE TABLE IF NOT EXISTS isolated_sessions (
    agent      text        NOT NULL,
    branch     text        NOT NULL DEFAULT '',
    session_id text        NOT NULL,
    messages   jsonb       NOT NULL DEFAULT '[]'::jsonb,
    tokens_in  bigint      NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (agent, branch, session_id)
);

CREATE TABLE IF NOT EXISTS isolated_idempotency (
    agent      text        NOT NULL,
    request_id text        NOT NULL,
    status     text        NOT NULL,
    response   jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (agent, request_id)
);

CREATE TABLE IF NOT EXISTS isolated_usage (
    id                bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    agent             text        NOT NULL,
    branch            text        NOT NULL DEFAULT '',
    model             text        NOT NULL,
    input_tokens      bigint      NOT NULL,
    output_tokens     bigint      NOT NULL,
    cache_read_tokens bigint      NOT NULL DEFAULT 0,
    latency_ms        bigint      NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS isolated_usage_agent_created_idx ON isolated_usage (agent, created_at);

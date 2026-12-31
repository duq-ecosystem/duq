-- +goose Up
CREATE TABLE IF NOT EXISTS telemetry_spans (
    trace_id       text        NOT NULL,
    span_id        text        NOT NULL,
    parent_span_id text        NOT NULL DEFAULT '',
    service        text        NOT NULL,
    name           text        NOT NULL,
    kind           text        NOT NULL DEFAULT '',
    turn           bigint,
    started_at     timestamptz NOT NULL,
    duration_ms    bigint      NOT NULL,
    status         text        NOT NULL,
    error          text        NOT NULL DEFAULT '',
    attributes     jsonb       NOT NULL DEFAULT '{}'::jsonb,
    events         jsonb       NOT NULL DEFAULT '[]'::jsonb,
    PRIMARY KEY (trace_id, span_id)
);

CREATE INDEX IF NOT EXISTS telemetry_spans_started_at_idx        ON telemetry_spans (started_at DESC);
CREATE INDEX IF NOT EXISTS telemetry_spans_turn_idx              ON telemetry_spans (turn);
CREATE INDEX IF NOT EXISTS telemetry_spans_status_started_at_idx ON telemetry_spans (status, started_at DESC);

CREATE TABLE IF NOT EXISTS telemetry_usage (
    id                    bigserial   PRIMARY KEY,
    at                    timestamptz NOT NULL,
    trace_id              text        NOT NULL DEFAULT '',
    span_id               text        NOT NULL DEFAULT '',
    turn                  bigint,
    task                  text        NOT NULL,
    engine                text        NOT NULL,
    model                 text        NOT NULL DEFAULT '',
    level                 text        NOT NULL,
    input_tokens          bigint      NOT NULL DEFAULT 0,
    output_tokens         bigint      NOT NULL DEFAULT 0,
    cache_read_tokens     bigint      NOT NULL DEFAULT 0,
    cache_creation_tokens bigint      NOT NULL DEFAULT 0,
    reasoning_tokens      bigint      NOT NULL DEFAULT 0,
    usage_state           text        NOT NULL DEFAULT '',
    duration_ms           bigint      NOT NULL DEFAULT 0,
    status                text        NOT NULL DEFAULT 'ok',
    error                 text        NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS telemetry_usage_at_idx       ON telemetry_usage (at DESC);
CREATE INDEX IF NOT EXISTS telemetry_usage_task_at_idx  ON telemetry_usage (task, at DESC);
CREATE INDEX IF NOT EXISTS telemetry_usage_trace_id_idx ON telemetry_usage (trace_id) WHERE trace_id <> '';
CREATE INDEX IF NOT EXISTS telemetry_usage_turn_idx     ON telemetry_usage (turn) WHERE turn IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS telemetry_usage;
DROP TABLE IF EXISTS telemetry_spans;

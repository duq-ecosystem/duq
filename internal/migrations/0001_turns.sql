-- +goose Up
CREATE TABLE sessions (
    chat_id        bigint PRIMARY KEY,
    engine_session text   NOT NULL
);

CREATE TABLE turns (
    update_id   bigint      PRIMARY KEY,
    chat_id     bigint      NOT NULL,
    text        text        NOT NULL,
    state       text        NOT NULL CHECK (state IN ('queued', 'running', 'finished', 'delivered')),
    instance    text,
    answer      text,
    error       text,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX turns_open ON turns (chat_id, update_id) WHERE state <> 'delivered';

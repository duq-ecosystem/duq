-- +goose Up
CREATE TABLE events (
    seq        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    turn       bigint      REFERENCES events (seq),
    type       text        NOT NULL,
    origin     text        UNIQUE,
    data       jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
DROP TABLE turns;
DROP TABLE sessions;

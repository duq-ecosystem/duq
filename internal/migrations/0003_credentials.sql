-- +goose Up
CREATE TABLE credentials (
    engine   text PRIMARY KEY,
    secret   text NOT NULL,
    saved_at timestamptz NOT NULL DEFAULT now()
);

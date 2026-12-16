-- +goose Up
CREATE TABLE users (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    owner      boolean     NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_one_owner ON users ((true)) WHERE owner;

CREATE TABLE channel_accounts (
    channel     text        NOT NULL,
    external_id text        NOT NULL,
    address     text        NOT NULL,
    user_id     uuid        NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (channel, external_id)
);

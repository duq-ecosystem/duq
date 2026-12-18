-- +goose Up
-- The events of the conversation, in order: the journal (A-6).
CREATE TABLE events (
    seq        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    turn       bigint      REFERENCES events (seq),
    type       text        NOT NULL,
    origin     text        UNIQUE,
    data       jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- The people Duq knows, and the one owner.
CREATE TABLE users (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    owner      boolean     NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_one_owner ON users ((true)) WHERE owner;

-- The accounts of the users in the channels.
CREATE TABLE channel_accounts (
    channel     text        NOT NULL,
    external_id text        NOT NULL,
    address     text        NOT NULL,
    user_id     uuid        NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (channel, external_id)
);

-- The keys Duq presents to the outside itself, each sealed under DUQ_STORE_KEY and bound to its name.
CREATE TABLE secrets (
    name   text  PRIMARY KEY,
    sealed bytea NOT NULL
);

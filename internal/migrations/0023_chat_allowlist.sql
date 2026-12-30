-- +goose Up
CREATE TABLE IF NOT EXISTS chat_policies (
    channel         text        NOT NULL,
    address         text        NOT NULL,
    kind            text        NOT NULL CHECK (kind IN ('dm', 'group')),
    status          text        NOT NULL CHECK (status IN ('allowed', 'pending', 'blocked')),
    title           text        NOT NULL DEFAULT '',
    sender_id       text        NOT NULL DEFAULT '',
    require_mention boolean     NOT NULL DEFAULT true,
    prompt          text        NOT NULL DEFAULT '',
    pending_text    text        NOT NULL DEFAULT '',
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (channel, address)
);

-- +goose Down
DROP TABLE IF EXISTS chat_policies;

-- +goose Up
-- Paired owner devices (P-4): their identity, audio capabilities, and lifecycle.
CREATE TABLE IF NOT EXISTS nodes (
    name         text        PRIMARY KEY CHECK (name ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
    audio_in     boolean     NOT NULL DEFAULT false,
    audio_out    boolean     NOT NULL DEFAULT false,
    wake_word    boolean     NOT NULL DEFAULT false,
    version      text        NOT NULL DEFAULT '',
    paired_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz
);

INSERT INTO nodes (name)
SELECT substring(name FROM 6)
FROM secrets
WHERE name LIKE 'node/%'
ON CONFLICT (name) DO NOTHING;

-- The owner's account in the internal live-voice channel (A-23).
INSERT INTO channel_accounts (channel, external_id, address, user_id)
SELECT 'voice', 'owner', 'voice', id
FROM users
WHERE owner
ON CONFLICT (channel, external_id) DO NOTHING;

-- +goose Up
ALTER TABLE chat_policies
    ADD COLUMN IF NOT EXISTS parent_address text NOT NULL DEFAULT '';

UPDATE chat_policies
SET parent_address = split_part(address, '/topic/', 1)
WHERE char_length(parent_address) = 0 AND strpos(address, '/topic/') > 1;

ALTER TABLE triggers
    ADD COLUMN IF NOT EXISTS channel text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS address text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE triggers
    DROP COLUMN IF EXISTS address,
    DROP COLUMN IF EXISTS channel;

ALTER TABLE chat_policies
    DROP COLUMN IF EXISTS parent_address;

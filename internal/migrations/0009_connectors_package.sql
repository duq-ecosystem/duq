-- +goose Up
-- What a server without an address is published as, which Duq runs to reach it: its type, identifier, version and
-- arguments; null for a server with an address. The headers of such a server are the variables of its package.
ALTER TABLE connectors ADD COLUMN package json;

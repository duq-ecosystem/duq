-- +goose Up
-- signing_in is true from the moment the link of a sign-in to the server is given until the outcome of the sign-in is
-- kept: the core that starts reads it to end a sign-in the core before it left begun.
ALTER TABLE connectors ADD COLUMN signing_in boolean NOT NULL DEFAULT false;

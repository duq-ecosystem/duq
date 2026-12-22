-- +goose Up
-- sign_in is the link of the sign-in to the server that is under way: set when the link is given, emptied when the
-- outcome of the sign-in is kept. A core that starts ends every sign-in a core before it left under way.
ALTER TABLE connectors ADD COLUMN sign_in text NOT NULL DEFAULT '';

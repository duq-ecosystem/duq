-- +goose Up
-- The MCP servers the owner connected; connected_at is null until their tools were read. headers and
-- connector_tools.input_schema are json, not jsonb: they keep the text a server gave, which jsonb would reorder and
-- refuse when it holds the escape \u0000.
CREATE TABLE connectors (
    name         text        PRIMARY KEY,
    title        text        NOT NULL,
    url          text        NOT NULL,
    transport    text        NOT NULL,
    headers      json        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    connected_at timestamptz
);

-- The tools of the connectors as they were read, in the server's order, and how each runs.
CREATE TABLE connector_tools (
    connector    text    NOT NULL REFERENCES connectors (name) ON DELETE CASCADE,
    position     integer NOT NULL,
    name         text    NOT NULL,
    description  text    NOT NULL,
    input_schema json    NOT NULL,
    state        text    NOT NULL,
    PRIMARY KEY (connector, position)
);

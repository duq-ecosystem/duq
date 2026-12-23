-- +goose Up
-- The connectors and what the owner decided about their tools, anew: nothing a server says of its tools is kept any
-- more, and no connection made before is carried over. The secrets of the connectors go with them, so that none is
-- left without its connector; no other table and no other secret is touched.
DROP TABLE connector_tools;
DROP TABLE connectors;

-- The MCP servers the owner connected; connected_at is null until the connection is finished. id is the identity a
-- decision and a secret are of: a name is given again after a removal. headers is json, not jsonb: it keeps the text a
-- server gave. sign_in is the link of the sign-in that is under way, or empty.
CREATE TABLE connectors (
    name         text        PRIMARY KEY,
    id           text        NOT NULL UNIQUE DEFAULT gen_random_uuid()::text,
    title        text        NOT NULL,
    url          text        NOT NULL,
    transport    text        NOT NULL,
    headers      json        NOT NULL,
    connected_at timestamptz,
    sign_in      text        NOT NULL DEFAULT ''
);

-- How the owner decided that a tool of a server runs, by the tool's name. A tool without a row asks the owner.
CREATE TABLE connector_tools (
    connector text NOT NULL REFERENCES connectors (id) ON DELETE CASCADE,
    name      text NOT NULL,
    state     text NOT NULL,
    PRIMARY KEY (connector, name)
);

DELETE FROM secrets WHERE split_part(name, '/', 1) IN ('connector', 'oauth');

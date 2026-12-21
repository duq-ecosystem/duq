## ADDED Requirements

### Requirement: The connectors name their servers and their registry by ports

The connectors SHALL declare the port of the connected MCP servers and the port of the registry of servers, with the
values they carry, and SHALL be given both. The connectors SHALL NOT import the client of the servers or the client
of the registry; only the composition root SHALL import them.

#### Scenario: Pipeline: The connectors do not import their clients

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/connectors/mcp` or of `internal/connectors/registry` anywhere but
  `cmd/duq`

#### Scenario: Pipeline: A kept sign-in keeps its form

- **WHEN** the client of the servers keeps a sign-in
- **THEN** what it gives to be kept is the JSON object with the keys `client_id`, `client_secret`, `token_url`,
  `auth_style` and `token` it was

#### Scenario: The owner uses a connected server and the catalogue as before

- **WHEN** the owner sends `/connectors`, asks for a tool of a server connected by a sign-in and approves its card,
  and asks Duq to search the catalogue for a word
- **THEN** the connectors are listed, the tool's answer follows the approval, and servers of the registry are named

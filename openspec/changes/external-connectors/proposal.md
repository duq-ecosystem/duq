# Proposal

## Why

Duq has an approval gate and no tool to pass through it. The owner wants to give Duq tools the way every MCP client
does: pick a server from a catalogue and press one button, or give its address, with the standard followed so that a
server that speaks MCP connects. This change is the first of four (`docs/capabilities.md` 37–40): the catalogue, the
connection by address, the servers that need no sign-in or a key. OAuth, servers published as packages, and a search
over tools come in the three changes after it.

## What Changes

- Three commands of the core, in every channel, answered by the core itself, never kept in the journal:
  `/connect` (the catalogue, a search of the registry, a connection by name or address), `/connectors` (what is
  connected, with its tools, a refresh and a removal) and `/key` (the key a server asks for).
- The catalogue has two sources: a list shipped with Duq (`featured.json`), shown first, and the official MCP
  Registry (`DUQ_MCP_REGISTRY_URL`, the Registry API v0.1), searched live.
- A connection reads the server's tools once and keeps their definitions. The model is given the kept definitions,
  so a server cannot change what a tool says after the owner saw it; `Refresh` reads them again and shows what
  changed.
- Every tool starts as one that asks: its call waits for the owner's confirmation (`owner-approval`). Under the
  connection's message the owner presses a tool to move it between `asks`, `free` and `off`.
- The tools of the connected servers reach every engine through the approval gate, all at once, in a constant
  order, each named `<connector>_<tool>`.
- Choice buttons of the channel port come in rows, and a message with them can be updated.

## What is stored

- Table `connectors`: one row per connected server — `name` (primary key), `title`, `url`, `transport`, `headers`
  (the declared headers of the server, JSON), `created_at`, `connected_at` (null until its tools were read). It exists
  because a connection must survive a restart.
- Table `connector_tools`: one row per tool of a connector — `connector`, `position`, `name`, `description`,
  `input_schema`, `state` (`asks`, `free`, `off`). It exists because the model is given the definitions the owner
  saw, and because the owner's choice per tool must survive a restart.
- Store of secrets: `connector/<name>`, the values of the server's secret headers as one JSON object.

## What is deliberately absent

- OAuth: a server that answers 401 without a key to ask for is refused with that word (`connector-sign-in`).
- Servers that have only `packages` and no `remotes` are not offered (`local-connectors`).
- A search over tools: every tool that is not `off` is given to the model (`tool-discovery`).
- MCP resources, prompts, sampling, roots, elicitation and MCP Apps; the result of a call is its text.
- Trust in a server's tool annotations: `readOnlyHint` and `destructiveHint` are not read.
- A mirror or a cache of the registry; a rating or a check of the servers the registry lists.
- Removal of the owner's `/key` message from the chat.
- A change of a connected server's address or headers: the owner removes it and connects it again.

## Capabilities

### New Capabilities

- `external-connectors`: the catalogue, the connection, the keys, the tools of connected MCP servers.

### Modified Capabilities

- `start-signal`: the commands of the core now include `connect`, `connectors` and `key`.
- `engine-command`: a channel sends choices in rows, returns the message's identifier and updates a message.

## Impact

- Code: new `internal/connectors` (port of the store, the provider of tools, `featured.json`),
  `internal/connectors/connectorstest`, `internal/connectors/postgres`, `internal/connectors/mcp` (the client, on
  `github.com/modelcontextprotocol/go-sdk`, already a dependency), `internal/connectors/registry` (the Registry API over
  `net/http`); `internal/migrations` (`0002_connectors.sql`); `internal/channel`, `internal/channel/telegram`;
  `internal/agent`; `cmd/duq`; `deploy/.env.example`, `deploy/compose.yaml`; `.golangci.yaml` (import rules);
  `test/integration` (the contract suite on Postgres); `AGENTS.md`, `docs/capabilities.md`.
- Variables: `DUQ_MCP_REGISTRY_URL`, `DUQ_CONNECTORS_SEARCH_LIMIT`, `DUQ_CONNECTORS_TIMEOUT`.
- No new dependency and no new process.

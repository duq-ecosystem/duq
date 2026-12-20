## Why

Every tool of every connected MCP server goes to the model with every call. One server with 64 tools made a call of
the `native` engine carry 55 288 input tokens, and the text of its connection filled several screens of the chat.
The owner asked from the start for tools given to the model on demand.

The design follows what the agent products that work with any model ship, read in their source: Hermes Agent
(`tool_search`, `tool_describe`, `tool_call`), OpenClaw (`tool_search`, `tool_describe`, `dispatch_action`) and the
Docker MCP Gateway (`mcp-exec`), and the MCP documentation for clients ("Progressive Tool Discovery").

## What Changes

- The tools of the connected servers are no longer listed to the model. The model is given three tools of the core
  instead: `tool_search` finds tools by words and returns a short record of each, `tool_describe` returns the full
  definition of one, and `tool_call` calls one by its name.
- The tools of the core itself (the six that manage the connectors) stay listed as they are.
- A call through `tool_call` is checked against the tool's kept schema and passes the approval gate as the tool it
  names: the owner's card shows the server's tool, and a `free` tool runs at once.
- The description of `tool_search` lists the connected servers with the names of their tools, and falls back to the
  number of tools of each server when the list is longer than `DUQ_TOOLS_LISTING_LIMIT` bytes.
- The text of a connection names the tools without their descriptions, on one line.
- Two new variables: `DUQ_TOOLS_SEARCH_LIMIT`, the most tools one search returns, 5 in `deploy/.env.example`, and
  `DUQ_TOOLS_LISTING_LIMIT`, 4096.
- The capability map: `tool-discovery` is 39, `local-connectors` is 40, and the map says that the four rows of the
  MCP connectors are parts of one feature.

## What is stored

Nothing new. The definitions searched are the ones the table `connector_tools` already keeps.

## What is deliberately absent

- A threshold below which every definition is listed. Claude Code, Codex, Hermes, OpenClaw and OpenCode defer every
  MCP tool by default; the threshold of the MCP documentation (1–5 % of the context window) would add a second path
  and a count of tokens the core does not have for every engine.
- A search by meaning (embeddings) or by a model. None of the products read ships one by default; Goose removed its
  model router.
- Adding a found tool's definition to the model's list of tools. Claude Code and Codex do it through features of
  their own providers; with any other provider a changed list drops the prompt cache, and a runtime that reads the
  tools over MCP may ignore a changed list.
- A separate path for the Claude Code CLI through its own tool search. OpenClaw has one; here every engine takes the
  same three tools (`A-11`).
- A search over the tools of the core, over servers that are not connected (that is `connectors_search`), stemming of
  words, and a limit the model sets itself.

## Capabilities

### New Capabilities

- `tool-discovery`: the model finds the tools of the connected servers by a search and calls them by name.

### Modified Capabilities

- `external-connectors`: the requirement "The model is given a server's tools as they were kept" — the tools are
  reached through `tool_call` instead of being listed to the model.

## Impact

- `internal/tools`: `Tool` gains `Deferred` and `Group`.
- New package `internal/discovery`: the provider that wraps a `tools.Provider`.
- `internal/connectors`: the server tools carry the two marks; the text of a connection.
- `internal/agent`, `cmd/duq`: the wrapper around the gate's view of a turn, the two variables.
- `deploy/.env.example`, `deploy/compose.yaml`, `test/integration`, `test/compose`: the two variables.
- `.golangci.yaml`: the import rule of `internal/discovery`. `go.mod`: `github.com/google/jsonschema-go`, already a
  dependency of the MCP SDK, becomes a direct one.
- `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`.
- No new table, process or migration.

## Why

Every tool of every connected MCP server goes to the model with every call. One server with 64 tools made a call of
the `native` engine carry 55 288 input tokens, and the text of its connection filled several screens of the chat.
The owner asked from the start for tools given to the model on demand. The MCP documentation for clients names the
way, progressive tool discovery: the host keeps the definitions and gives the model a search over them.

## What Changes

- The tools of the connected servers are no longer listed to the model. The model is given two tools of the core
  instead: `tools_search`, which finds tools of the connected servers by a regular expression and returns their
  full definitions, and `tools_call`, which calls a found tool by its name.
- The tools of the core itself (the six that manage the connectors) stay listed as they are.
- A call through `tools_call` passes the approval gate as the tool it names: the owner's card shows the server's
  tool, and a `free` tool runs at once.
- The description of `tools_search` names the connected servers and how many tools each has, so the model knows
  what there is to search.
- The text of a connection names the tools without their descriptions, on one line.
- A new variable, `DUQ_TOOLS_SEARCH_LIMIT`, the most tools one search returns, 5 in `deploy/.env.example`.
- The order of the capability map: `tool-discovery` is 39, `local-connectors` is 40, and the map says that the four
  rows of the MCP connectors are parts of one feature.

## What is stored

Nothing new. The definitions searched are the ones the table `connector_tools` already keeps.

## What is deliberately absent

- A threshold below which every definition is listed: there is one path, as in Claude Code, which defers every MCP
  tool by default.
- A search by meaning (embeddings) or by a ranking of words (BM25): the search is a regular expression, one of the
  two searches Anthropic's tool search offers, and needs no dependency.
- Adding a found tool's definition to the model's list of tools: the list a model is given does not change within a
  conversation, so the prompt cache holds and no engine has to take a changed list.
- A search over the tools of the core, over servers that are not connected (that is `connectors_search`), and
  connecting or disconnecting a server by the model's own decision.

## Capabilities

### New Capabilities

- `tool-discovery`: the model finds the tools of the connected servers by a search and calls them by name.

### Modified Capabilities

- `external-connectors`: the requirement "The model is given a server's tools as they were kept" — the tools are
  found and called through the two tools of the core instead of being listed to the model.

## Impact

- `internal/tools`: `Tool` gains `Deferred` and `Group`.
- New package `internal/discovery`: the provider that wraps a `tools.Provider`.
- `internal/connectors`: the server tools carry the two marks; the text of a connection.
- `internal/agent`, `cmd/duq`: the wrapper around the gate's view of a turn, the new variable.
- `deploy/.env.example`, `deploy/compose.yaml`, `test/integration`, `test/compose`: the new variable.
- `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`.
- No new dependency, table, process or migration.

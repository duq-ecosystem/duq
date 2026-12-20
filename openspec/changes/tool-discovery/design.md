## Context

`connectors.Provider.List` returns the six managing tools and every tool of every connected server that is not
`off`. The agent gives each step `gate.ForTurn(...)`, the approval gate's view of that list; the `native` adapter
sends the list as the `tools` of the chat completion, and the runtimes read it through `internal/engine/mcpbridge`.
The gate's view looks a called tool up in the list by its name: a tool with `Consequences` becomes a pending
approval, another runs at once.

The MCP documentation for clients (modelcontextprotocol.io, "Client Best Practices", "Progressive Tool Discovery")
describes the pattern: the host fetches the definitions as normal, defers injecting them into the model's context,
and provides a lightweight `search_tools` meta-tool. On the prompt cache it names two ways: append a found definition
after the cache breakpoint, or "route every call through a single stable `call_tool({name, args})` meta-tool so the
array never changes". Anthropic's tool search returns up to 5 matches by default and offers a regular-expression
search over tool names, descriptions, argument names and argument descriptions. Claude Code defers every MCP tool by
default.

## Goals / Non-Goals

**Goals:** a model call carries no definition of a server's tool the model did not ask for; one mechanism for the
three engines, outside the adapters (`A-11`); the approval gate and the journal of approvals unchanged.

**Non-Goals:** see "What is deliberately absent" of the proposal.

## Decisions

### D-1. Two marks on a tool

`tools.Tool` gains `Deferred bool` — the tool is found by a search and not listed to the model — and `Group string`,
the name of what the tool belongs to. `connectors.Provider.List` sets `Deferred` and `Group` (the connector's name)
on every server tool; the managing tools carry neither. The order of the list is unchanged.

### D-2. The provider of the discovery

The package `internal/discovery` has `New(inner tools.Provider, limit int) tools.Provider`. It imports
`internal/tools` only.

- `List` returns the tools of `inner` that are not deferred, in their order. When `inner` has at least one deferred
  tool, it appends `tools_search` and `tools_call`, neither with consequences.
- The description of `tools_search` is a constant sentence followed by `Servers: <group> (<n> tools), …`, the groups
  in the order of their first tool. Its schema takes `pattern`, a required string.
- `tools_search` compiles `(?i)` + `pattern` with the standard `regexp` (RE2, linear in the input, so no bound on
  the pattern is needed). A tool matches when the expression matches its name, its description, or the name or the
  `description` of a top-level property of its input schema. The result is the JSON object
  `{"tools":[{"name":…,"description":…,"input_schema":…}],"more":<n>}`: the first `limit` matches in the order of
  the list, and `more`, the number of matches left out. A pattern that does not compile gives the error result
  `<pattern> is not a regular expression: <cause>`. No match gives `{"tools":[],"more":0}`.
- `tools_call` takes `name`, a required string, and `arguments`, an object, `{}` when absent. For a deferred tool of
  `inner` it returns `inner.Call(ctx, name, arguments)`. For any other name it gives the error result
  `No tool <name>. Find tools with tools_search.` and calls nothing.
- Any other name goes to `inner.Call` unchanged, so a tool of the core runs as before, and a deferred tool the model
  calls by its own name runs as through `tools_call`.

### D-3. Where it is placed

`internal/agent` wraps the gate's view of a turn: `discovery.New(a.gate.ForTurn(&rec, nextID), limit)`. A call of
`tools_call` therefore reaches the gate under the name of the server's tool: the pending approval, the card and
the events `approval.*` and `tool.executed` name the server's tool, and a `free` tool runs at once. The model's
reply in the journal holds the call of `tools_call` with `name` and `arguments`. `ExecuteApproved` is unchanged.

`limit` is `agent.Limits.ToolsSearch`, read by `cmd/duq` from `DUQ_TOOLS_SEARCH_LIMIT` (required, above zero, as
`DUQ_CONNECTORS_SEARCH_LIMIT` is checked). `deploy/.env.example` has `DUQ_TOOLS_SEARCH_LIMIT=5`, `deploy/compose.yaml`
passes it to the core.

### D-4. The text of a connection

`Manager.connected` answers `<title> is connected as <name> with <n> tools: <tool>, <tool>.` — the tools' own names
in their kept order — then the line `Left out: …` when there is one, then `Every tool asks the owner before it
runs.`. The same text is what a finished sign-in tells the owner.

### D-5. Tests

Unit tests: `internal/discovery` against `toolstest.Memory`; `internal/connectors` for the marks and the text;
`internal/agent` for a `tools_call` of a tool with consequences that ends as a pending approval of that tool. No
integration test is added; the two that start the core are given the new variable.

## Risks / Trade-offs

- A model calls a tool through a wrapper less surely than a listed one → the search returns the full schema, and
  `tools_call` passes the server's own answer about wrong arguments back; verified on the three engines.
- A model does not think of searching → the description of `tools_search` names the servers; `connectors_list` still
  names every tool.
- One more model step before the first call of a server's tool → accepted; it is what the pattern costs.
- The description of `tools_search` changes when a server is connected or removed, which drops the prompt cache once.

## Migration Plan

`duq deploy` runs the installer, which takes `DUQ_TOOLS_SEARCH_LIMIT` from `.env.example`. Nothing is migrated.

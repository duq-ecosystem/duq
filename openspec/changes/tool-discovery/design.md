## Context

`connectors.Provider.List` returns the six managing tools and every tool of every connected server that is not
`off`. The agent gives each step `gate.ForTurn(...)`, the approval gate's view of that list; the `native` adapter
sends the list as the `tools` of the chat completion, and the runtimes read it through `internal/engine/mcpbridge`.
The gate's view looks a called tool up in the list by its name: a tool with `Consequences` becomes a pending
approval, another runs at once.

What the products do, read in their source:

| | Deferred when | Search | A found tool is called | The model is told beforehand |
|---|---|---|---|---|
| Claude Code | always, by default | weighted words over name and description | directly (the provider expands it) | the tools' names |
| Codex CLI | always | BM25 over name, description, argument names | directly, in the next call | the sources' names |
| Hermes Agent | always | weighted words: name 3, description 1 | `tool_call` | a listing by server, cut by a budget |
| OpenClaw | above 8 192 bytes of schemas | words over names and descriptions | `dispatch_action` | a listing by server, 4 096 bytes |
| Docker MCP Gateway | when switched on | BM25 | `mcp-exec` | nothing |
| LibreChat | per tool, when switched on | BM25 or a regular expression | directly | a listing by server |

The products that call a found tool directly rely on their provider keeping the prompt cache when a definition is
added. The ones that work with any provider call it through one stable tool. The MCP documentation names both and
says of the second: "route every call through a single stable `call_tool({name, args})` meta-tool so the array
never changes". Results are 5 in Claude Code, Hermes and LibreChat, 8 in Codex and OpenClaw; the products with a
calling tool return short records and give the full schema by a describing tool.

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

The package `internal/discovery` has `New(inner tools.Provider, limits Limits) tools.Provider`, with
`Limits{Search, Listing int}`. It imports `internal/tools` and `github.com/google/jsonschema-go/jsonschema`.

`List` returns the tools of `inner` that are not deferred, in their order. When `inner` has at least one deferred
tool, it appends `tool_search`, `tool_describe` and `tool_call`, none with consequences.

**The listing.** The description of `tool_search` is a constant text — what the three tools are for, and that a
query is written in English words — followed by `Servers:` and one line for each group in the order of its first
tool: `<group>: <name>, <name>`. When those lines together are longer than `Limits.Listing` bytes, each line is
`<group>: <n> tools` instead. The text depends on the kept tools only, so it changes when a server is connected,
refreshed or removed, and not between calls.

**`tool_search`** takes `query`, a required string. The query is lowered and split into words at every character
that is neither a letter nor a digit. A tool scores, for each word, 3 when its name contains the word, otherwise 1
when its description or the name of a top-level property of its input schema contains it; the comparison ignores
case. Tools that score 0 are left out. The result is the JSON object
`{"tools":[{"name":…,"description":…,"required":[…]}],"more":<n>}`: the `Limits.Search` best, by the score and then
by the order of the list; `description` is the description cut at 500 characters; `required` is the `required` of
the input schema; `more` is the number of matches left out. A query without a word gives the error result
`tool_search takes query: words of what the tool does.`.

**`tool_describe`** takes `name`, a required string, and returns `{"name":…,"description":…,"input_schema":…}` of
that deferred tool, whole.

**`tool_call`** takes `name`, a required string, and `arguments`, an object, `{}` when absent. The arguments are
checked against the tool's input schema with `jsonschema-go` (`Schema.Resolve`, `Resolved.Validate`); arguments
that do not fit give the error result `<name>: <the validation error>` and call nothing, and a kept schema that
does not resolve is not checked against. Then it returns `inner.Call(ctx, name, arguments)`.

A name that is not a deferred tool of `inner` gives, in `tool_describe` and in `tool_call`, the error result
`No tool <name>. Find tools with tool_search.` and calls nothing. Any other tool name goes to `inner.Call`
unchanged, so a tool of the core runs as before.

### D-3. Where it is placed

`internal/agent` wraps the gate's view of a turn: `discovery.New(a.gate.ForTurn(&rec, nextID), limits)`. A call of
`tool_call` therefore reaches the gate under the name of the server's tool: the pending approval, the card and the
events `approval.*` and `tool.executed` name the server's tool, and a `free` tool runs at once. The model's reply
in the journal holds the call of `tool_call` with `name` and `arguments`. `ExecuteApproved` is unchanged.

`agent.Limits` gains `ToolsSearch` and `ToolsListing`, read by `cmd/duq` from `DUQ_TOOLS_SEARCH_LIMIT` and
`DUQ_TOOLS_LISTING_LIMIT` (required, above zero, as `DUQ_CONNECTORS_SEARCH_LIMIT` is checked).
`deploy/.env.example` has `DUQ_TOOLS_SEARCH_LIMIT=5` and `DUQ_TOOLS_LISTING_LIMIT=4096`; `deploy/compose.yaml`
passes them to the core.

### D-4. The text of a connection

`Manager.connected` answers `<title> is connected as <name> with <n> tools: <tool>, <tool>.` — the tools' own names
in their kept order — then the line `Left out: …` when there is one, then `Every tool asks the owner before it
runs.`. The same text is what a finished sign-in tells the owner.

### D-5. Tests

Unit tests: `internal/discovery` against `toolstest.Memory`; `internal/connectors` for the marks and the text;
`internal/agent` for a `tool_call` of a tool with consequences that ends as a pending approval of that tool. No
integration test is added; the two that start the core are given the new variables.

## Risks / Trade-offs

- Words match only what is written: a query in another language finds nothing → the description of `tool_search`
  asks for English words and lists the tools' names, as OpenClaw does.
- A model calls a tool through a wrapper less surely than a listed one → `tool_describe` gives the schema, and
  `tool_call` answers wrong arguments with what is wrong; verified on the three engines.
- Up to two more model steps before the first call of a server's tool → accepted; it is what the pattern costs.
- The Claude Code CLI defers the tools of an MCP server by itself and now sees nine tools, so its own search has
  nothing to defer; one path for every engine is chosen over using it.

## Migration Plan

`duq deploy` runs the installer, which takes the two variables from `.env.example`. Nothing is migrated.

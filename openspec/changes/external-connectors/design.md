# Design

## Context

See `proposal.md`. Today `cmd/duq` builds `approval.NewGate(nil)`: no provider of tools. `tools.Provider` is
`List` and `Call`; a `tools.Tool` has `Name`, `Description`, `InputSchema`, `Consequences`. The engines get the gated
provider of a turn; A-11 switches the vendors' own tool search off, so every engine is given every tool. A tool
with `Consequences` runs only after the owner pressed `Approve` on its card, which shows the tool's name,
description and arguments. The core answers `/engine` itself in `agent.accept`. The store of secrets keeps
`<kind>/<name>`.

The standard (researched 2026-12-20): the MCP Registry API v0.1 (`GET /v0.1/servers?search=&version=latest&limit=`,
`GET /v0.1/servers/{name}/versions/latest`, no sign-in), whose entries are `server.json`: `remotes[]` with `type`
(`streamable-http` or `sse`), `url`, `headers[]` (`name`, `description`, `isRequired`, `isSecret`, optional `value`
with `{variable}` placeholders). The Go SDK gives `StreamableClientTransport` and `SSEClientTransport`.

## Goals / Non-Goals

**Goals:** the owner asks in words and presses `Approve` once; a server with a key needs one message more; what the
model is told about a tool is what was kept at the connection.

**Non-Goals:** OAuth, packages, tool search (the next three changes).

## Decisions

### D-1. The store port `internal/connectors`

```go
type Header struct {
	Name, Description, Value string // Value: the declared template, empty when the owner's key is the whole value
	Required, Secret        bool
}
type Connector struct {
	Name, Title, URL, Transport string // Transport: "streamable-http" or "sse"
	Headers                     []Header
	Connected                   bool
}
type State string // "asks", "free", "off"
type Tool struct {
	Position                 int
	Name, Description        string
	InputSchema              json.RawMessage
	State                    State
}
type Store interface {
	Add(ctx, Connector) error                      // ErrExists for a taken name
	Get(ctx, name string) (Connector, error)       // ErrNotFound
	List(ctx) ([]Connector, error)                 // by name
	Remove(ctx, name string) error                 // with its tools
	SetTools(ctx, name string, tools []Tool) error // replaces the tools, marks the connector connected
	Tools(ctx, name string) ([]Tool, error)        // by position
	SetState(ctx, name string, position int, s State) error
}
```

`connectorstest` holds the contract suite and the store in memory; `internal/connectors/postgres` the adapter on the
tables of `0002_connectors.sql` (`connector_tools.connector` references `connectors.name` with `ON DELETE CASCADE`;
its primary key is `(connector, position)`). `test/integration` runs the suite against Postgres.

### D-2. The MCP client `internal/connectors/mcp`

```go
type Server struct {
	URL, Transport string
	Headers        map[string]string
}
type Client struct{ /* http.RoundTripper, timeout */ }
func (c *Client) Tools(ctx, s Server) ([]Definition, error)                          // tools/list, every page
func (c *Client) Call(ctx, s Server, tool string, args json.RawMessage) (tools.Result, error)
```

Each call opens a session with the SDK's `StreamableClientTransport` (`sse`: `SSEClientTransport`), whose HTTP client
adds the headers and uses the given `http.RoundTripper`, does its work and closes the session. The time of one call
is bounded by `DUQ_CONNECTORS_TIMEOUT` seconds through the context. A response with the status 401 is
`ErrUnauthorized`. The result of a call is the text of its text contents joined by a newline; a content of another
type is the line `[<type>]`; `isError` is kept. The package is the only importer of the SDK's client outside
`internal/engine/mcpbridge`.

Rejected: a kept session per server — state in memory that a restart loses and a reconnect must repair.

### D-3. The catalogue

`internal/connectors/featured.json`, embedded: the servers shown first, each `name` (the connector's name), `title`,
`description`, `url`, `transport`. Its content is the servers that answered without a sign-in on 2026-12-20:
`context7` (`https://mcp.context7.com/mcp`), `deepwiki` (`https://mcp.deepwiki.com/mcp`), `microsoft-learn`
(`https://learn.microsoft.com/api/mcp`), `huggingface` (`https://huggingface.co/mcp`), `cloudflare-docs`
(`https://docs.mcp.cloudflare.com/mcp`), `gitmcp` (`https://gitmcp.io/docs`), all `streamable-http`. A unit test
checks the file's form; task 4.2 connects each on production and removes one that does not connect.

`internal/connectors/registry`: `Search(ctx, words) ([]Entry, error)` calls
`GET <DUQ_MCP_REGISTRY_URL>/v0.1/servers?search=<words>&version=latest&limit=<DUQ_CONNECTORS_SEARCH_LIMIT>`;
`Get(ctx, name)` calls `GET .../v0.1/servers/<name, path-escaped>/versions/latest`. An entry is kept only when its
status is `active` and it has a remote of the type `streamable-http` or `sse`; its first such remote is the one
used. A status other than 200 is an error with the status.

The connector's name of a registry entry: the part of its name after the last `/`, in lower case, every run of
characters outside `[a-z0-9]` turned into `-`, the `-` at the ends cut, at most 24 characters. Of an address: its
host, by the same rule.

### D-4. The tools that manage the connections

`connectors.Manager` (in `internal/connectors`) holds the actions over the store, the client, the registry, the
featured list and the store of secrets. Each action returns text; a failure of the outside is text that says so,
never an error of the turn.

| Tool | Consequences | Arguments | Action |
|---|---|---|---|
| `connectors_search` | no | `query` (may be empty) | The featured servers not connected yet, then, for a non-empty query, `registry.Search`. One line per server: `<name> — <title>: <description>`, with `(needs a key)` when it declares a required secret header. The name is the featured name or the registry name. Nothing: `Nothing found for "<query>".` |
| `connectors_list` | no | — | Every connector: its name, title, address, `waits for a key` when it does, and its tools with their states; none: `No MCP server is connected.` |
| `connectors_connect` | yes | `server`: a name `connectors_search` returned, or an `https://` address | Connects the server, as below |
| `connectors_set_tools` | yes | `connector`, `tools` (names; empty for all), `state` (`asks`, `free`, `off`) | `Store.SetState` for each, then `<title>: <n> tools set to <state>.`; an unknown connector, tool or state is named |
| `connectors_refresh` | no | `connector` | Reads the tools again: one with the same name, description and schema keeps its state, a new or changed one is `asks`; `<title>: new <names>; changed <names>; gone <names>.`, each part `none` when empty |
| `connectors_remove` | yes | `connector` | Deletes the connector, its tools and its secret: `<title> is removed.` |

A call whose arguments are not a JSON object, hold a key the tool does not take, or lack a required one (`server`
of `connectors_connect`; `connector` of `connectors_set_tools`, `connectors_refresh` and `connectors_remove`; `state`
of `connectors_set_tools`) or give it empty, does nothing and returns
`<tool> takes <its arguments, comma-separated>; <what is wrong>.`, so that the model calls it again rightly. Found on
production: a model sent `name` for `server`, and the empty server went to the registry.

The tools' descriptions tell the model what each is for, that a tool of a server asks the owner before every call
until the owner says it may run freely, and that a key is never taken from the conversation: the owner sends
`/key <connector> <key>`.

Connecting (`server` that is a featured name or a featured server's address: that entry; another that begins with
`https://`: that address, title its host, transport `streamable-http`; otherwise `registry.Get`):
1. A connector of its name exists: `<title> is already connected.`
2. `Store.Add`. A declared header that is required and secret has no kept value:
   `<title> needs a key: <the header's description>. The owner sends: /key <name> <key>`, and the connector waits.
3. `Client.Tools`. `ErrUnauthorized`: the connector is removed, `<title> asks for a sign-in Duq cannot do yet.`
   Another error: removed, `<title> did not connect: <error>`.
4. Each tool becomes a `Tool` in the server's order with the state `asks`; a tool whose model name (D-5) is longer
   than 64 characters or equals an earlier one's is left out. `Store.SetTools`.
5. `<title> is connected as <name>.`, one line per tool with the first line of its description, `Left out: <names>`
   when any, and `Every tool asks the owner before it runs.`

`Manager.Key(name, key)`: no such connector, or no required secret header without a value:
`Nothing asks for a key.` Otherwise the key becomes the value of the first such header — the key itself, or the
header's declared `value` with its one placeholder replaced by the key — kept in `connector/<name>`; when another
header still waits, its question is returned; otherwise connecting continues at step 3.

Rejected: a tool that takes the key from the model — the key would pass through the model's provider and stay in the
journal.
Rejected: buttons and menus for the catalogue and the tools' states — the owner asked to talk to Duq, and Duq has
the tools to do it.

### D-4a. The commands of the core

`internal/agent/connect.go`; `agent.New` is given, after `Engines`,
`Connectors func(ctx context.Context, command string, words []string) (string, error)`, which `cmd/duq` binds to
`Manager.Command`. A message of the owner whose command is `connect`, `connectors` or `key` is not appended to the
journal: the core calls `Connectors` with the command and the words after it and sends the returned text to the
address the command came from. A stranger's gets the stranger's reply.

`Manager.Command` maps, and answers a form it does not know with the usage of that command, one line per form:

| Command | Action |
|---|---|
| `/connect` | `connectors_search` with an empty query |
| `/connect <server>` (one word with `/` or `https://`, or a featured name) | connecting |
| `/connect <words>` | `connectors_search` of the words |
| `/connectors` | `connectors_list` |
| `/connectors refresh <name>`, `/connectors remove <name>` | the refresh, the removal |
| `/connectors <name> <state>`, `/connectors <name> <tool> <state>` | `connectors_set_tools` for all, for one |
| `/key <name> <key>` | `Manager.Key` |

A command is the owner's own word, so it runs at once, without a card.

### D-5. The tools for the model

`connectors.Provider` (in `internal/connectors`) is a `tools.Provider` over `Manager`, the store, the client and the
secrets. `List`: the six tools of D-4, then the tools of every connected connector by connector name and position,
without the `off` ones; `Name` `<connector>_<tool>` with every character outside `[a-zA-Z0-9_-]` of the tool's name
turned into `_`; `Consequences` true for `asks`. `Call` routes a name of D-4 to `Manager`; any other name is found
among the kept tools, the secret headers are read, and `Client.Call` is called with the server's own tool name. An
unknown name is an error. No connector may be named `connectors`: such a server is connected as `connectors-mcp`.
The list changes only when a connection changes, so a prompt cache holds between the steps.

`cmd/duq` builds `approval.NewGate(provider)`.

### D-6. The Antigravity runtime is given the tools whole

Found on production with the first tools that take arguments: since `agy` 1.5.26 the runtime in `agy acp` loads the
tools of a client's MCP server lazily. The model is given their names only and is told to read each schema from a
file, which it cannot: the adapter gives it no file tool (A-12). It guessed the arguments, and it did not learn of a
server's tools connected during the session. The native engine and the Claude Code CLI give the model every tool
whole.

In `internal/engine/antigravity`:
- `session/new` and `session/load` carry `_meta` `{"antigravity":{"eagerMcpServers":["duq"]}}` (the name is
  `mcpbridge.ServerName`): the runtime registers the server's tools up front, each with its description and schema,
  and the model calls `mcp_duq_<tool>`, which `allowsTool` already admits.
- The runtime process is kept while the system text, the bridge's address and the offered tools are the same; the
  tools are compared by a SHA-256 over each tool's name, description and input schema in the offered order. When
  they differ the process is stopped and started, as it already is for another system text, and the session is
  loaded again, so the runtime reads the tools anew.

Rejected: a mark `antigravity/alwaysLoad` on each tool in the bridge — the bridge also serves the Claude Code CLI,
and what one runtime needs stays in its adapter (A-11).
Rejected: giving the model a file tool to read the schemas — the runtime's built-in tools stay off (A-12).

## Risks / Trade-offs

- A key typed into the chat stays in the chat's history → named in `proposal.md`; the owner deletes the message.
- The Antigravity runtime drops eager tools without a word when they outgrow its prompt budget (its issue 2228) →
  the owner has Duq turn tools `off`; `tool-discovery` follows.
- A server with many tools fills the context → the owner has Duq turn tools `off`; `tool-discovery` follows.
- The model connects a server the owner did not mean → connecting is a tool with consequences: the card shows the
  server before anything is connected.
- The registry lists servers nobody checked → every tool asks first until the owner frees it, and its definition is
  the one the owner saw.
- A featured server stops answering → the owner is told `did not connect`; the list is corrected in a release.

## Migration Plan

`0002_connectors.sql` creates the two tables at the start of the core. `.env` gains the three variables at the next
install or deployment, with the values of `.env.example`.

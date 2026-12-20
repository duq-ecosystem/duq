# Design

## Context

See `proposal.md`. Today `cmd/duq` builds `approval.NewGate(nil)`: no provider of tools. `tools.Provider` is
`List` and `Call`; a `tools.Tool` has `Name`, `Description`, `InputSchema`, `Consequences`. The engines get the gated
provider of a turn; A-11 switches the vendors' own tool search off, so every engine is given every tool. The core
answers `/engine` itself in `agent.accept` and sends choice buttons through `channel.Choices`. The store of secrets
keeps `<kind>/<name>`.

The standard (researched 2026-12-20): the MCP Registry API v0.1 (`GET /v0.1/servers?search=&version=latest&limit=`,
`GET /v0.1/servers/{name}/versions/latest`, no sign-in), whose entries are `server.json`: `remotes[]` with `type`
(`streamable-http` or `sse`), `url`, `headers[]` (`name`, `description`, `isRequired`, `isSecret`, optional `value`
with `{variable}` placeholders). The Go SDK gives `StreamableClientTransport` and `SSEClientTransport`.

## Goals / Non-Goals

**Goals:** a server without a sign-in connects with one press; a server with a key with one press and one message;
what the model is told about a tool is what the owner saw.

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
checks the file's form; task 5.2 connects each on production and removes one that does not connect.

`internal/connectors/registry`: `Search(ctx, words) ([]Entry, error)` calls
`GET <DUQ_MCP_REGISTRY_URL>/v0.1/servers?search=<words>&version=latest&limit=<DUQ_CONNECTORS_SEARCH_LIMIT>`;
`Get(ctx, name)` calls `GET .../v0.1/servers/<name, path-escaped>/versions/latest`. An entry is kept only when its
status is `active` and it has a remote of the type `streamable-http` or `sse`; its first such remote is the one
used. A status other than 200 is an error with the status.

The connector's name of a registry entry: the part of its name after the last `/`, in lower case, every run of
characters outside `[a-z0-9]` turned into `-`, the `-` at the ends cut, at most 24 characters. Of an address: its
host, by the same rule.

### D-4. The commands

`internal/agent/connect.go`; `agent.New` is given `Connectors` (the store, the client, the registry, the featured
list, the store of secrets) after `Engines`. All texts go to the address of the command or the press.

`/connect`:
- no word: `Connect an MCP server:` with one button per featured server not connected yet (`featured:<name>`, label
  its title), one per row, and the lines `Search: /connect <words>` and `By address: /connect https://…`.
- one word that begins with `https://`: connect the address (the title is the host, transport `streamable-http`).
- one word that contains `/`: `registry.Get`, then connect the entry.
- otherwise: `registry.Search` of the words. No entry: `Nothing found for "<words>".` Else `Found for "<words>":`,
  one line per entry `<title or name> — <description>`, and one button per entry (`server:<registry name>`, label the
  title or name); an entry whose choice identifier is longer than 48 bytes gets no button and its line ends with
  `/connect <registry name>`.

A press on `featured:<name>` or `server:<name>` connects that server.

Connecting a server:
1. A connector of its name exists: `<title> is already connected: /connectors`.
2. `Store.Add`. For each declared header that is required and secret, without a kept value: send
   `<title> needs a key: <header's description>. Send /key <name> <key>` and stop.
3. `Client.Tools`. `ErrUnauthorized`: the connector is removed and `<title> asks for a sign-in Duq cannot do yet.`
   is sent. Another error: removed, `<title> did not connect: <error>`.
4. Each tool becomes a `Tool` in the server's order with the state `asks`; a tool whose model name (D-5) is longer
   than 64 characters or equals an earlier one's is left out and named in the line `Left out: …`. `Store.SetTools`.
5. The tools' message is sent (below).

`/key <name> <key>`: no such connector, or nothing to ask: `Nothing asks for a key.` Otherwise the key becomes the
value of the first required secret header without one — the key itself, or the header's `value` with its one
placeholder replaced by the key — kept in `connector/<name>`; then connecting continues at step 2.

The tools' message: `<title>: <n> tools. ● asks first, ○ runs freely, ✕ off. Press a tool to change it.` with one
button per tool, one per row: `<mark> <tool name>`, identifier `tool:<connector>:<position>`; more than 90 tools go
into further messages of 90. A press moves the tool `asks` → `free` → `off` → `asks` (`Store.SetState`) and updates
that message's buttons (`UpdateChoices`).

`/connectors`: none connected: `No MCP server is connected: /connect`. Else `Connected:` with a row of three buttons
per connector: `<title>` (`tools:<name>`, sends the tools' message), `Refresh` (`refresh:<name>`), `Remove`
(`remove:<name>`). Refresh reads the tools again: a tool with the same name, description and schema keeps its state;
a new or changed one is `asks`; it sends `<title>: <a> new, <b> changed, <c> gone.` and the tools' message. Remove
deletes the connector and its secret and sends `<title> is removed.`

In a channel without choices every button is a line with its command instead: `/connect <name>`,
`/connectors tools|refresh|remove <name>`, `/connectors <name> <tool> asks|free|off`; these commands work in every
channel.

A stranger's command gets the stranger's reply; a stranger's press is ignored.

### D-5. The tools for the model

`connectors.Provider` (in `internal/connectors`) is a `tools.Provider` over the store, the client and the secrets.
`List`: the tools of every connected connector by connector name and position, without the `off` ones; `Name`
`<connector>_<tool>` with every character outside `[a-zA-Z0-9_-]` of the tool's name turned into `_`;
`Consequences` true for `asks`. `Call` finds the tool by that name, reads the secret headers and calls
`Client.Call` with the server's own tool name. An unknown name is an error. The list changes only when the owner
changes it, so a prompt cache holds between the steps.

`cmd/duq` builds `approval.NewGate(provider)`.

### D-6. Choices in rows

`channel.Choices` becomes

```go
SendChoices(ctx, address, text string, rows [][]Choice) (messageID string, err error)
UpdateChoices(ctx, address, messageID, text string, rows [][]Choice) error
```

`ChoicePress` gains `MessageID`; an identifier is at most 48 bytes. Telegram: one keyboard row per row,
`editMessageText` with the keyboard for the update, `message is not modified` counting as success. The engine menu
sends its buttons as one row.

## Risks / Trade-offs

- A key typed into the chat stays in the chat's history → named in `proposal.md`; the owner deletes the message.
- A server with many tools fills the context → the owner turns tools `off`; `tool-discovery` follows.
- The registry lists servers nobody checked → every tool asks first until the owner frees it, and its definition is
  the one the owner saw.
- A featured server stops answering → the owner is told `did not connect`; the list is corrected in a release.

## Migration Plan

`0002_connectors.sql` creates the two tables at the start of the core. `.env` gains the three variables at the next
install or deployment, with the values of `.env.example`.

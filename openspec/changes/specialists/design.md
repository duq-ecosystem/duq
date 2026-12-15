# Design

## Context

Builds on `telegram-text-turn`: the engine interface and the Antigravity adapter, the node's turn handler
(`internal/node/turns.go`), the engine double (`test/doubles/agy`) and the conformance suite. Requirement and scenario
names refer to the spec deltas of this change.

Facts checked on the real runtime (Antigravity CLI 1.5.30, ACP, `toolPermission: strict`) before this design:

- `session/new` with `_meta: {"antigravity": {"systemPrompt": {"append": "<text>"}}}` gives the model that text as
  system text.
- Before the model first calls a tool of an MCP server, the runtime makes it read the tool's description with its
  own file tool: a permission request with `toolCall.name` equal to `read_file` and `toolCall.rawInput.Path` equal to
  `<home>/.gemini/antigravity-cli/mcp/<server name>/<tool>.json`. When that read is refused the turn ends without
  text. (Found on production: the first delegation failed with "the model tried to use a tool".)
- `session/load` accepts the same `_meta` system text and `mcpServers` as `session/new`, and the model of the loaded
  session sees both.
- `session/new` with `mcpServers: [{"type": "http", "name": "duq", "url": "<url>", "headers": [...]}]` gives the model
  the tools of that server. Each call asks permission with `toolCall.name` equal to `call_mcp_tool` and
  `toolCall.rawInput` equal to `{"ServerName": "duq", "ToolName": "<tool>", "Arguments": {...}}`; the options are
  `allow` (kind `allow_once`) and `deny` (kind `reject_once`). After `allow` the tool's result reaches the model.

## Decisions

### D-1 Rules

`docs/architecture.md` gains, after A-16:

- **A-17** The owner talks to one lead agent. The lead's context holds the conversation and nothing of the work
  done for it: the work of a subject area is done by that area's specialist.
- **A-18** A specialist runs in an engine session of its own, with its own instructions, and returns one short
  result. Nothing else of its work enters the lead's context. A specialist does not see the conversation; what it
  needs is in the task the lead writes.
- **A-19** Specialists do not talk to each other and do not delegate. Delegation is for a task that stands on its
  own; work whose parts depend on each other stays with one agent.
- **A-20** An agent's context names what exists and loads the detail when it is needed: the lead sees one line per
  domain, a specialist sees one line per skill of its domain.
- **A-21** Duq is extended by domains, without code and without rebuilding: a domain is a directory with a
  description, the specialist's instructions, and the addresses of its tool servers. Tools reach an engine only
  through the Model Context Protocol. The domains Duq ships have the same form as an added one.

### D-2 Domains

New package `internal/agents`.

A domain directory `<name>/`:

- `domain.json`, decoded with `encoding/json` and `DisallowUnknownFields`:
  `{"description": "<one line>", "tools": [{"name": "<name>", "url": "<url>", "secret_env": "<VARIABLE>"}]}`.
  `tools` and `secret_env` are optional. Names match `^[a-z][a-z0-9-]{0,31}$` and are not `duq`
  (`engine.NodeToolServer`); tool server names are unique inside a domain; `url` parses with scheme `http` or `https`
  and a host; `description` is non-empty and has no line break.
- `agent.md`: the specialist's instructions, non-empty after trimming.

Built-in domains are embedded with `go:embed` from `internal/agents/domains/<name>/`: `secretary`, `steward`, `scout`,
`shopper`, `operator` (the areas of the proposal), each without `tools`. Their texts are written in task 1.1, in
English, without personal names: the role, that the answer is the whole result and must be short, and that the
domain has no tools yet, so the specialist works from the task alone and says plainly what it cannot do. The lead's
instructions are `internal/agents/lead.md` (embedded, plain text): A-17 and A-18 — hand the work of an area to its
specialist with a task that contains everything needed, and give the owner the result.

`agents.Load(dir string, getenv func(string) string) (Set, error)` reads the embedded domains and then every
directory of `dir` (an entry that is not a directory is an error). Every error names the domain and the fault:
`domain gamma: agent.md: <cause>`, `domain gamma: domain.json: <cause>` (the JSON decoder's message names an unknown
field), `domain steward: built in`, `domain gamma: tool server x: GAMMA_SECRET is not set`. The secret of a tool
server is read from the node's environment once, here. The node reports a load error under the variable's name:
`DUQ_NODE_DOMAINS_DIR: domain gamma: …`. The linter's rule that only `internal/node` imports `internal/engine` gains
`internal/agents`.

`Set.Specialist(name) (Agent, bool)`; `Set.LeadSystem() string` (requirement "The lead knows its domains");
`Agent{Name, Description, Instructions string; Tools []engine.ToolServer}`.

Configuration: `DUQ_NODE_DOMAINS_DIR`, an absolute path the node creates when it is missing (as it does for
`DUQ_NODE_ENGINE_DIR`); `.env.example` sets `/etc/duq-node/domains` with a comment. Domains are read once, at start.

### D-3 Engine interface

`internal/engine/engine.go`:

```go
// Request is one turn.
type Request struct {
	// Session is the session to continue; empty starts a new one.
	Session string
	// Text is the message.
	Text string
	// System is the system text of the session. It is applied when the session is opened in the runtime.
	System string
	// Tools are the tool servers of the session; none means the session has no tools.
	Tools []ToolServer
}

// ToolServer is an MCP server (streamable HTTP) the runtime may call.
type ToolServer struct {
	// Name is the server's name inside the runtime.
	Name string
	URL  string
	// Secret, when not empty, is sent as "Authorization: Bearer <Secret>".
	Secret string
}

// NodeToolServer is the name of the node's own tool server.
const NodeToolServer = "duq"

Turn(ctx context.Context, req Request, emit func(Event)) (newSession, answer string, err error)
```

### D-4 Antigravity adapter

`newSession`, and the `session/load` of a session this process has not opened, pass one HTTP MCP server per
`Request.Tools` entry (its name, URL, and the header `Authorization` when it has a secret) and, in `session/new`
only, `Meta` `{"antigravity": {"systemPrompt": {"append": <System>}}}` when `System` is not empty. The adapter keeps
the tool server names of each open session.

`session/load` passes the same `Meta` system text as `session/new`, so a session opened before the system text
changed gets the current one.

`RequestPermission` selects the option of kind `allow_once` in two cases, where `<server>` is one of the session's
tool server names:

- `toolCall.name` is `call_mcp_tool` and `toolCall.rawInput.ServerName` is `<server>`;
- `toolCall.name` is `read_file` and `filepath.Clean` of `toolCall.rawInput.Path` is a file directly inside
  `<os.UserHomeDir()>/.gemini/antigravity-cli/mcp/<server>`.

In every other case it selects `reject_once`, marks the turn rejected, as before, and logs `tool refused` with the
field `tool` (the request's `toolCall.name`), so that a refused tool can be named from the node's log.

### D-5 The node's tool server

`internal/node/tools.go`, library `github.com/modelcontextprotocol/go-sdk` v1.9.1 (`mcp.NewServer`,
`mcp.NewStreamableHTTPHandler`). At start the node listens on `127.0.0.1:0`, generates a secret of 32 random bytes in
hexadecimal, logs `tools listening` with the field `addr`, and serves the handler on every path behind a check of
`Authorization: Bearer <secret>` (401 otherwise, compared with `subtle.ConstantTimeCompare`). The URL given to the
engine is `http://<addr>`. When the node stops it closes the listener and the open connections (`http.Server.Close`);
an error of `Serve` other than the closed server stops the node. No configuration variable is added.

One tool, `delegate`, description `Hand a task to the specialist of a domain and get its result.`, input
`{agent: "The domain's name", task: "Everything the specialist needs to do the work"}`:

1. `Set.Specialist(agent)`; absent → tool error `unknown agent: <agent>`.
2. `engine.Turn(ctx, Request{Text: task, System: specialist.Instructions, Tools: specialist.Tools}, emit)` with an
   `emit` that drops the events; `ctx` is the context of the tool call.
3. An error → tool error with the error's text. Otherwise the answer is the tool's text result.
4. After the specialist's turn, log `delegation done` with the fields `agent` and `outcome` (`answered` or `failed`).

The specialist's session identifier is dropped; the session is never continued.

### D-5a Domains with a runner

`domain.json` may have `"runner": {"url": "<url>", "secret_env": "<VARIABLE>"}` (the same rules as a tool server's
`url` and `secret_env`). Such a domain has no `agent.md` and no `tools`; either one present is the load error
`domain gamma: runner: agent.md is not allowed` or `domain gamma: runner: tools are not allowed`.
`Agent` gains `Runner *engine.ToolServer` (its `Name` is the domain's name).

For such a domain step 2 of `delegate` is replaced: the node connects to the runner with the go-sdk client
(`mcp.NewClient`, `mcp.StreamableClientTransport`, the header `Authorization` when there is a secret), calls the tool
`run` with `{"task": <task>}` under the context of the tool call, closes the session, and returns the text content of
the result, or the tool error's text as the error. A result that is not exactly one text block is the error
`runner returned no text`. Steps 3 and 4 are unchanged.

This is the whole contract of a domain that brings its own runtime: an MCP server with the tool `run(task) → text`.
What runs behind it — one agent or many, any language — is the domain's business. A runner answers within the
lead's turn; work that takes longer is accepted and reported by the runner in its own words.

`test/doubles/tools` gains the tool `run`, which answers as `echo` does; the world adds the domain `remote`.
`README.md`, section "Domains", describes both forms.

### D-6 The lead's turn

`internal/node/turns.go` builds the request of a turn command as
`Request{Session, Text, System: set.LeadSystem(), Tools: []ToolServer{{Name: engine.NodeToolServer, URL, Secret}}}`.

A node restart during a delegation ends both turns; the lead's turn then fails by the existing rule (requirement "A
node restart fails the running turn" of `telegram-text-turn`). Nothing is added for it.

### D-7 Doubles

`test/doubles/agy` gains:

- It keeps the system text and the MCP servers of `session/new` and of `session/load`, per session.
- `!system` answers `echo: <system text>`.
- `!tool <server> <text…>`: when the session has no MCP server of that name the answer is
  `echo: no tool server <server>`. Otherwise the double first asks permission for `read_file` of
  `<its HOME>/.gemini/antigravity-cli/mcp/<server>/<tool>.json` and then for `call_mcp_tool`, both shaped as the real
  runtime does (Context); on `reject_once` it ends the turn without text, as for `!act`; on `allow_once` it calls the tool
  `echo` of that server with `{"text": <text>}` through the go-sdk client (`mcp.StreamableClientTransport`, the
  configured headers) and answers `tool: <text result>` or, for a tool error, `tool failed: <error text>`.
- `!delegate <agent> <task…>`: the same against the server `duq` and its tool `delegate` with
  `{"agent", "task"}`; the answers are `delegated: <text result>`, `delegate failed: <error text>`, and
  `echo: no tool server duq`.

New `test/doubles/tools`: `Start(t, name, secret string) (url string)` serves, with the go-sdk, one tool `echo` that
returns `<name>: <text>` or the tool error `boom` for the text `boom`, and answers 401 without the bearer secret when
`secret` is not empty.

### D-8 Tests

- `test/conformance`: the four engine scenarios, with a `test/doubles/tools` server.
- `test/e2e/world_test.go`: the world writes the domains `alpha` and `beta` of the requirement "Tests use test
  domains and a tool server double" into a temporary `DUQ_NODE_DOMAINS_DIR`.
- `test/e2e/specialists_test.go` and `test/e2e/node_config_test.go`: one test per remaining scenario.
- `test/compose`: the environment file's `DUQ_NODE_DOMAINS_DIR` is a temporary directory.

### D-9 Documents

`docs/architecture.md`: D-1. `docs/capabilities.md`: `specialists` is order 2 ("The work of a subject area is done
by its specialist in its own context; a new area is added as a domain, without code"), `task-board` is order 3, and
the row `external-connectors` is removed (a third-party tool server is connected as a domain). `README.md`: a section
"Domains" — the form of the directory, where to put it, that the node is restarted, and that a domain's tools get
what the specialist sends them. `AGENTS.md`, repository table: `internal/agents` — "The lead's instructions and the
built-in domains" — "Adding or changing a domain"; `test/doubles/tools`. The timers of libraries (design D-12 of
`telegram-text-turn`) gain the go-sdk's session keep-alive and HTTP defaults (library defaults, none set by us). The
requirement "Tests use doubles of Telegram and of the engine runtime" of `telegram-text-turn` is not changed; the
new prompts are named by this capability's own requirement.

## Risks / Trade-offs

- Two turns run in one runtime process during a delegation. The adapter already keeps turns per session; the real
  runtime was not tried with it. The production scenario checks it.
- Whether a loaded session keeps its system text and accepts a new tool server address after a node restart was not
  tried; the production scenario checks it (second half).
- The runtime reads the machine user's own global rules and MCP servers. On the production server root has none. A
  machine where it has them would show them to the model; their tools are refused by D-4, their rule files are read
  only if the model asks for a file tool, which is refused too.
- A domain is trusted by the owner who installs it: its description enters the lead's context, its tools get what
  the specialist sends. Nothing checks a domain's text.
- The node does not check that a domain's tool server answers; a dead server shows as the specialist's failed tool
  call.
- A specialist without the conversation may lack something it needs. A-18 puts the duty on the lead's task text.
- Delegation multiplies tokens. It is the price of a small lead context.

## Migration Plan

Push; the pipeline deploys. The owner runs the production scenario (task 4.2).

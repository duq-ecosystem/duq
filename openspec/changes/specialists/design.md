# Design

## Context

Builds on `telegram-text-turn`: the engine interface and the Antigravity adapter, the node's turn handler
(`internal/node/turns.go`), the engine double (`test/doubles/agy`) and the conformance suite. Requirement and scenario
names refer to the spec deltas of this change.

Facts checked on the real runtime (Antigravity CLI 1.5.30, ACP, `toolPermission: strict`) before this design:

- `session/new` with `_meta: {"antigravity": {"systemPrompt": {"append": "<text>"}}}` gives the model that text as
  system text.
- `session/new` with `mcpServers: [{"type": "http", "name": "duq", "url": "<url>", "headers": [...]}]` gives the model
  the tools of that server. Each call asks permission with `toolCall.name` equal to `call_mcp_tool` and
  `toolCall.rawInput` equal to `{"ServerName": "duq", "ToolName": "<tool>", "Arguments": {...}}`; the options are
  `allow` (kind `allow_once`) and `deny` (kind `reject_once`). After `allow` the tool's result reaches the model.

## Decisions

### D-1 Rules of context division

`docs/architecture.md` gains, after A-16:

- **A-17** The owner talks to one lead agent. The lead's context holds the conversation and nothing of the work
  done for it: work of one area is done by a specialist agent.
- **A-18** A specialist runs in an engine session of its own, with its own instructions, and returns one short
  result. Nothing else of its work enters the lead's context. A specialist does not see the conversation; what it
  needs is in the task the lead writes.
- **A-19** Specialists do not talk to each other and do not delegate. Delegation is for a task that stands on its
  own; work whose parts depend on each other stays with one agent.
- **A-20** An agent's context names what exists and loads the detail when it is needed: the lead sees one line per
  specialist, a specialist sees one line per skill or tool group of its area.

### D-2 Agents

New package `internal/agents`. Files `internal/agents/files/<name>.md`, embedded with `go:embed`:

```
---
description: <one line>
---
<instructions>
```

`duq.md` is the lead (its description is unused); every other file is a specialist. This change ships:

| File | Area (the description says when the lead goes to it) |
|---|---|
| `steward.md` | The owner's daily affairs: notes, mail, calendar, home |
| `shopper.md` | Finding, comparing, and ordering goods; orders and returns |
| `architect.md` | Design of a change to Duq itself: specification, decomposition, review |
| `qa.md` | Failing tests for the scenarios of a specification |
| `builder.md` | The minimum code that makes those tests pass |
| `sre.md` | The running system: failures, alerts, releases, load |

The texts are written in task 1.1, in English, without personal names. Each specialist's instructions state its
role, that its answer is the whole result and must be short, and that it has no tools yet: it works from the task
text alone and says plainly what it cannot do. The lead's instructions state A-17 and A-18: hand work of an area to
its specialist with a task that contains everything needed, and give the owner the result.

API: `agents.Load() (Set, error)` parses every file once at node start (a file without the two `---` lines or with
an empty description or body is an error: the node stops at start); `Set.Lead() Agent`; `Set.Specialist(name)
(Agent, bool)`; `Set.LeadSystem() string` — the lead's instructions, an empty line, and `- <name>: <description>` per
specialist sorted by name. `Agent{Name, Description, Instructions string}`. The front matter is split by hand on the
`---` lines and the `description: ` prefix; no YAML library.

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
	// Tools is the tool server of the session; nil means the session has no tools.
	Tools *ToolServer
}

// ToolServer is an MCP server (streamable HTTP) the runtime may call.
type ToolServer struct {
	URL    string
	// Secret is sent as "Authorization: Bearer <Secret>".
	Secret string
}

Turn(ctx context.Context, req Request, emit func(Event)) (newSession, answer string, err error)
```

The name of the tool server inside a runtime is the constant `engine.ToolServerName = "duq"`.

### D-4 Antigravity adapter

`newSession` and the `session/load` of a session this process has not opened pass
`McpServers` (one HTTP server named `engine.ToolServerName` with `URL` and the header `Authorization`, or an empty
list) and, in `session/new` only, `Meta` with the system text when `System` is not empty.

`RequestPermission` selects the option of kind `allow_once` when `toolCall.rawInput` decodes to an object whose
`ServerName` equals `engine.ToolServerName` and the request's `toolCall.name` is `call_mcp_tool`; in every other case
it selects `reject_once` and marks the turn rejected, as before.

### D-5 The node's tool server

`internal/node/tools.go`, library `github.com/modelcontextprotocol/go-sdk` v1.9.1 (`mcp.NewServer`,
`mcp.NewStreamableHTTPHandler`). At start the node listens on `127.0.0.1:0`, generates a secret of 32 random bytes in
hexadecimal, logs `tools listening` with the field `addr`, and serves the handler behind a check of
`Authorization: Bearer <secret>` (401 otherwise, compared with `subtle.ConstantTimeCompare`). The server stops with
the node. No configuration variable is added: the address and the secret live for one node process and reach the
runtime through `engine.Request.Tools`.

One tool, `delegate`, with the input `{agent string, task string}`:

1. `Set.Specialist(agent)`; absent → tool error `unknown agent: <agent>`.
2. `engine.Turn(ctx, Request{Text: task, System: specialist.Instructions}, emit)` with an `emit` that drops the
   events; `ctx` is the context of the tool call.
3. An error → tool error with the error's text. Otherwise the answer is the tool's text result.
4. Log `delegation done` with the fields `agent` and `outcome` (`answered` or `failed`).

The specialist's session identifier is dropped; the session is never continued.

### D-6 The lead's turn

`internal/node/turns.go` builds the request of a turn command as
`Request{Session, Text, System: set.LeadSystem(), Tools: &ToolServer{URL, Secret}}`.

A node restart during a delegation ends both turns; the lead's turn then fails by the existing rule (requirement "A
node restart fails the running turn" of `telegram-text-turn`). Nothing is added for it.

### D-7 Engine double

`test/doubles/agy` gains:

- It keeps the system text and the MCP servers of `session/new` per session (and the servers of `session/load`).
- `!system` answers `echo: <system text>`.
- `!delegate <agent> <task…>`: without an MCP server the answer is `echo: no tool server`. With one, the double sends
  `session/request_permission` shaped as the real runtime does (Context); on `reject_once` it ends the turn without
  text, as for `!act`; on `allow_once` it calls the tool `delegate` of that server with the go-sdk client
  (`mcp.StreamableClientTransport`, the configured header) and answers `delegated: <text result>` or, for a tool
  error, `delegate failed: <error text>`.
- `!history` is unchanged: it lists the prompts of its own session only.

### D-8 Tests

- `test/conformance`: the four engine scenarios of "Every engine adapter passes the tool and system text
  scenarios", with a tool server the suite starts itself (go-sdk, tool `delegate` as the scenarios say).
- `test/e2e/specialists_test.go`: one test per remaining scenario, on the existing `world` helpers. Scenarios that
  quote an agent's instructions or description read them through `internal/agents`.
- "Tool request without the secret is refused": the test reads `addr` from the node's `tools listening` line and
  posts an `initialize` request with `net/http`.

### D-9 Documents

`docs/architecture.md`: D-1. `docs/capabilities.md`: `specialists` is order 2 ("Work of one area is done by a
specialist in its own context; the conversation with Duq stays small"), `task-board` becomes order 3. `AGENTS.md`,
repository table: `internal/agents` — "The lead and the specialists: descriptions and instructions" — "Adding or
changing an agent". Design D-12 of `telegram-text-turn` listed the timers of libraries; this change adds the go-sdk's
session keep-alive and HTTP defaults (library defaults, none set by us).

## Risks / Trade-offs

- Two turns run in one runtime process during a delegation. The adapter already keeps turns per session; the real
  runtime was not tried with it. The production scenario checks it.
- Whether a loaded session keeps its system text and accepts a new tool server address after a node restart was not
  tried; the production scenario checks it (second half).
- The runtime reads the machine user's own global rules and MCP servers. On the production server root has none. A
  machine where it has them would show them to the model; their tools are refused by D-4, their rule files are read
  only if the model asks for a file tool, which is refused too.
- A specialist without the conversation may lack something it needs. A-18 puts the duty on the lead's task text.
- Delegation multiplies tokens. It is the price of a small lead context.

## Migration Plan

Push; the pipeline deploys. The owner runs the production scenario (task 4.2).

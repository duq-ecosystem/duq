# Design

## Context

See `proposal.md` for the motivation. Today `internal/turns` owns the tables `turns` and `sessions` and commands a
node over the bus; the node holds the engine; the conversation exists only inside the session of the vendor runtime;
`internal/telegram` is called by `internal/core` and calls into `internal/turns`. Checked on the Antigravity CLI
1.5.30 before this design was written: an agent file with `mainAgent: true` and `tools: []` replaces the vendor's
system text and removes its built-in tools; `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` moves the sign-in from the system
keyring to a file; `agy login --no-browser` signs in without a browser; the executable runs in
`gcr.io/distroless/base-debian12:nonroot` under another file name; the prompt response carries `usage`.

## Goals / Non-Goals

**Goals:**

- Every boundary of the core is a small interface in its own package; adapters sit below it; the application layer
  imports interfaces only; the linter forbids every other import.
- The existing capability, text in and text out, runs through the whole target architecture.
- A later capability adds an adapter, adds a small interface to a port package, or adds a use case to
  `internal/agent`. It never moves a boundary.

**Non-Goals:**

- Any behaviour the proposal lists as deliberately absent.
- A library for other projects: every package stays under `internal/`.

## Decisions

### D-1. `docs/architecture.md` is replaced by this text

Processes:

| ID | Process | Runs where | Responsibility |
|---|---|---|---|
| P-1 | `duq` (core) | server, compose | The agent: all logic, one Go process; starts the model runtime as its child |
| P-2 | Postgres | server, compose | The only store of state |
| P-3 | NATS JetStream | server, compose | The inbox; messages between the core and the nodes |
| P-4 | `duq-node` | any machine; a host service, not a container | Acts on the machine it runs on |

Connections: P-1 to the Telegram Bot API (HTTPS, long polling), to P-2 (SQL), to P-3 (NATS), to the model runtime
(child process, the runtime's protocol); P-4 to P-3 (NATS). There is no direct connection between P-1 and P-4 and
none between P-4 and P-2. Software outside this repository connects to Duq by MCP or by A2A, never over P-3.

Rules:

- **A-1** Duq is one agent with one conversation and one owner. Everything that makes it Duq lives in P-1: the
  journal, the context of every model call, the order of turns, compaction, memory, the choice of tools. None of it
  is left to a model runtime or its vendor.
- **A-2** P-1 has three layers. Ports: one package per boundary (`engine`, `channel`, `journal`, `inbox`, `memory`,
  `tools`, `tasks`), holding interfaces and their value types. Application: `internal/agent`, the use cases.
  Adapters: one package per implementation, below its port (`internal/engine/antigravity`). The programs `cmd/duq` and
  `cmd/duq-node` are composition roots: they read configuration, build adapters and hand them to the application.
- **A-3** Imports. `internal/dialog` imports the standard library only. A port package imports the standard library
  and `internal/dialog`. `internal/agent` imports the standard library, `internal/dialog` and port packages. An
  adapter imports its port, `internal/dialog`, `internal/bus`, `internal/gen` and its library; it imports no other
  adapter and not `internal/agent`. `cmd/duq-node` imports `internal/bus`, `internal/gen`, `internal/version`; nothing imports a `cmd`
  package. Third-party libraries: `pgx` only in `internal/journal/postgres`, `internal/migrations`, `cmd/duq`;
  `nats.go` only in `internal/bus`, `internal/inbox/jetstream`, `cmd/duq`, `cmd/duq-node`; `telego` only in
  `internal/channel/telegram`; the ACP library only in `internal/engine/antigravity`. Tests may import anything. The linter
  enforces this rule.
- **A-4** A port is small: at most five methods. A capability that needs more from a boundary adds a new interface
  to the port package; it does not widen an interface unless every adapter implements the addition.
- **A-5** NATS is used only across process boundaries and for the inbox. Parts of P-1 call each other through ports.
- **A-6** All state is in Postgres. The journal, the table `events`, is the single source of truth of the
  conversation: rows are appended, never changed, never deleted. Every other view of the conversation is derived
  from it. After a restart a process reads its state from Postgres; there is no reconciliation step.
- **A-7** Everything that starts a turn (a message of a channel, a notification of a delegated task, a webhook, a
  reminder) is published to the inbox, the stream `DUQ_INBOX`. One consumer appends it to the journal. Turns run one
  at a time, in journal order.
- **A-8** The model runtime runs next to the core, as its child process. A node runs no model.
- **A-9** Deployment is one static `compose.yaml`: `docker compose pull`, then `docker compose up -d --wait`. The
  only deployment logic is the fixed list of commands in `deploy/deploy.sh`. The node is installed on the host by two
  commands: `docker compose cp` of `duq-node` from the `duq` service, then `duq-node install`.
- **A-10** All configuration and secrets come from one `.env` file. `.env.example` lists every variable.
- **A-11** The core talks to a model runtime only through the engine port, which is independent of any runtime and
  shaped for an engine that keeps no session: every call carries the whole context. A runtime's own session is a
  cache the adapter manages. No code outside an adapter depends on a specific runtime; switching the runtime is a
  configuration change. Engines: the Antigravity CLI and the Claude Agent SDK, by subscription; the native engine,
  by API, is the target. The vendor's built-in tools, system text, compaction and tool search are switched off.
- **A-12** P-4 runs as a host service with root rights, never inside a container. A tool with consequences is added
  only after the `owner-approval` capability exists.
- **A-13** Each port with more than one possible adapter has exactly one conformance suite, written against the
  interface only. CI runs it against every adapter. A test that names an adapter, or is skipped for one, is a defect.
- **A-14** CI never calls a real model or a real platform. Each adapter runs against a recorded double placed at its
  outermost boundary. The adapter code under test is the real code, unchanged.
- **A-15** All code in this repository is Go.
- **A-16** Every message on the bus is a Protobuf message declared under `proto/` in a versioned package and
  carries the header `Duq-Request-Id`. A failed reply carries the header `Duq-Error`. A change that breaks a published
  message fails the pipeline.
- **A-17** Outward there are two protocols and no other: MCP for a tool that acts at once, A2A for a task handed to a
  system with its own agents, whose outcome returns through the inbox. A third-party MCP server is connected by its
  address, without code. Skills follow the Agent Skills format. There is no plugin format of Duq's own.
- **A-18** Nothing polls. A thing that happens later arrives as an event.
- **A-19** Where an industry standard or a maintained library exists, it is used: OpenTelemetry for telemetry and for
  the form of a model message, MCP, A2A, Agent Skills. The OpenTelemetry API is the telemetry port; Duq declares none
  of its own.
- **A-20** Long-term memory is behind the `memory` port; Hindsight is the main provider; another provider is another
  adapter. Memory is not part of the context assembly of A-1 until its capability says how.
- **A-21** The task board is a third-party tracker reached by MCP. Duq keeps no board of its own.

Stack: as today. Open questions: none.

### D-2. Packages

| Package | Kind | Holds |
|---|---|---|
| `internal/dialog` | values | `Message`, `Part`, `Role`, `Usage` |
| `internal/engine` | port | `Engine`, `Request`, `Reply`, `Config`, `Adapter`, `Stdio` |
| `internal/engine/antigravity` | adapter | The Antigravity CLI over ACP |
| `internal/engine/registry` | list | Adapters by name |
| `internal/channel` | port | `Channel`, `Inbound` |
| `internal/channel/telegram` | adapter | Polling, sending, splitting (today's `internal/telegram`) |
| `internal/journal` | port | `Journal`, `Event`, `ErrDuplicate` |
| `internal/journal/postgres` | adapter | Table `events` |
| `internal/inbox` | port | `Inbox`, `Input`, `ErrInvalid` |
| `internal/inbox/jetstream` | adapter | Stream `DUQ_INBOX` |
| `internal/memory`, `internal/tools`, `internal/tasks` | ports | Declared only (D-9) |
| `internal/agent` | application | The turn loop, the event types, the context assembly, the system text |
| `internal/bus` | infrastructure | Connection, subjects, envelope; the turn subjects and `TurnStream` are removed |
| `cmd/duq` | composition root | Today's `internal/core`: configuration, HTTP server, handlers, healthcheck, login |
| `cmd/duq-node` | composition root | Today's `internal/node` without `turns.go`: configuration, information responder, readiness, installer |

`internal/turns`, `internal/telegram`, `internal/core` and `internal/node` are removed. A package is named for what
it provides, in the Go manner, never for its layer; the adapter of the Antigravity CLI is `antigravity`, and its name
in `DUQ_ENGINE` is `antigravity`.

### D-3. `internal/dialog`

```go
type Role string     // "user", "assistant"
type PartType string // "text", "reasoning"
type Part struct {
    Type    PartType `json:"type"`
    Content string   `json:"content"`
}
type Message struct {
    Role  Role   `json:"role"`
    Parts []Part `json:"parts"`
}
// Text returns the contents of the text parts, concatenated.
func (m Message) Text() string
type Usage struct {
    InputTokens  int64 `json:"input_tokens"`
    OutputTokens int64 `json:"output_tokens"`
}
```

The form follows the message structure of the OpenTelemetry semantic conventions for generative AI (`role`, `parts`,
part types `text` and `reasoning`; later `tool_call` and `tool_call_response`) and its usage attribute names.

### D-4. The engine port

```go
type Request struct {
    System   string           // the system text
    Messages []dialog.Message // the context, oldest first; the last message is a user message
    Session  string           // the runtime session that produced the last assistant message, or empty
}
type Reply struct {
    Message dialog.Message // role assistant: a reasoning part when the model thought, then a text part
    Usage   dialog.Usage   // as the runtime reports for this call
    Session string         // the session to name in the next call; empty for an engine without sessions
}
type Engine interface {
    // Step gives the model the context and returns its next message.
    Step(ctx context.Context, req Request) (Reply, error)
    // Close stops the runtime.
    Close() error
}
type Config struct {
    Model   string // the runtime's identifier of the model
    Command string // absolute path of the runtime's executable
    Dir     string // absolute path of the directory that holds everything the runtime stores
    Log     *slog.Logger
}
type Stdio struct { In io.Reader; Out, Err io.Writer }
type Adapter struct {
    New   func(Config) (Engine, error)
    Login func(ctx context.Context, cfg Config, stdio Stdio) error
}
```

`ErrSessionLost` and `Event` are removed. The caller never runs two calls at once. `registry.Get(name)` returns the
`Adapter`; `registry.Names()` stays. The adapters are listed in a function, not in a package-level variable.

### D-5. The Antigravity adapter

- **Process.** One child `"<Command> acp --cli_dir_name=duq --agent duq --include-default-customizations=false"`,
  working directory `Dir`, environment of the core plus `HOME=<Dir>`, `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`,
  `AGY_CLI_AUTO_COMPACT_OVERRIDE=100%`. It starts with the first call and again after it has exited, as today.
- **Files written before each start.** `<Dir>/.gemini/antigravity-cli/duq/settings.json` with
  `{"toolPermission":"strict"}`, as today. `<Dir>/.gemini/config/agents/duq.md`:

  ```
  ---
  name: "duq"
  description: "Duq"
  mainAgent: true
  subagent: false
  inheritMcp: false
  tools: []
  mcpServers: []
  ---
  # Instructions
  <Request.System>
  ```

  A call whose `System` differs from the one the running process was started with stops the process and starts a new
  one.
- **Session.** `Request.Session` empty: `session/new`. Not empty and not open in this process: `session/load`; when
  the runtime answers that it has no such session (JSON-RPC code -32002), `session/new`. After `session/new` or
  `session/load` the model is set as today.
- **Prompt.** The tail is the messages after the last assistant message. In a continued session the prompt is one
  text block per message of the tail. In a new session with earlier messages the prompt starts with one more text
  block, the history:

  ```
  <conversation_history>
  <message role="user">one</message>
  <message role="assistant">echo: one</message>
  </conversation_history>
  ```

  one `message` line per earlier message, holding `Message.Text()` as it is.
- **Reply.** The thought chunks concatenated are the reasoning part, omitted when empty; the message chunks
  concatenated are the text part. `Usage` is `usage.inputTokens` and `usage.outputTokens` of the prompt response; a
  response without `usage` is the error `the engine reported no usage.` The errors `errToolRejected` and `errNoText`
  and the rejection of every permission request stay as today.
- **Login.** Runs `"<Command> login --no-browser"` with the same environment and directory and the given `Stdio`, and
  returns its failure.

### D-6. The channel port and the Telegram adapter

```go
type Inbound struct {
    ID      string // the platform's identifier of the message, unique within the channel
    Address string // where an answer to it goes
    Text    string
}
type Channel interface {
    // Name is the channel's name in origins and inputs.
    Name() string
    // Receive hands every inbound message to accept until ctx ends. A message is confirmed to the platform only
    // after accept returned nil; an error of accept ends Receive with that error.
    Receive(ctx context.Context, accept func(context.Context, Inbound) error) error
    // Send delivers text to the address.
    Send(ctx context.Context, address, text string) error
}
```

The Telegram adapter is today's client with `Poll` as `Receive`: `Name` is `telegram`, `ID` is the update identifier
and `Address` the chat identifier, both in decimal. The owner filter, the fixed reply to a message without text, the
split of long texts, the token check and the retry of `getUpdates` with `cenkalti/backoff` stay in it unchanged.

### D-7. The journal

```go
type Event struct {
    Seq    int64           // assigned by the journal
    Time   time.Time       // assigned by the journal
    Turn   int64           // Seq of the input.received of the turn; zero on an input.received
    Type   string
    Origin string          // on an input.received only
    Data   json.RawMessage
}
var ErrDuplicate = errors.New("origin already recorded")
type Journal interface {
    // Append adds the events in order, all or none. An event whose Origin the journal holds makes it return
    // ErrDuplicate.
    Append(ctx context.Context, events ...Event) error
    // Read returns the events with Seq above after, in order.
    Read(ctx context.Context, after int64) ([]Event, error)
}
```

Migration `0002_events.sql`:

```sql
CREATE TABLE events (
    seq        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    turn       bigint      REFERENCES events (seq),
    type       text        NOT NULL,
    origin     text        UNIQUE,
    data       jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
DROP TABLE turns;
DROP TABLE sessions;
```

`Append` runs one transaction that first takes `pg_advisory_xact_lock` with one constant key and then inserts. The
lock makes the order of `seq` the order of commits, so a reader that asks for "after N" never misses a row; without
it a sequence value taken by a slower transaction could appear below N later. A unique violation on `origin` becomes
`ErrDuplicate`.

Event types and their data, owned by `internal/agent`:

| Type | Data |
|---|---|
| `input.received` | `{"channel", "address", "message"}` |
| `turn.started` | `{}` |
| `model.replied` | `{"message", "usage", "session"}` |
| `turn.finished` | `{}` or `{"error"}` |
| `answer.delivered` | `{}` |

Tests compare event data as JSON values, not as text.

### D-8. The inbox

```go
type Input struct { Origin, Channel, Address, Text string }
var ErrInvalid = errors.New("invalid input")
type Inbox interface {
    // Put stores the input durably.
    Put(ctx context.Context, in Input) error
    // Consume hands every input to handle until ctx ends and removes it once handle returned nil. An input that
    // cannot be decoded, has no origin, or for which handle returns ErrInvalid is dropped. Any other error of
    // handle ends Consume with that error.
    Consume(ctx context.Context, handle func(context.Context, Input) error) error
}
```

`proto/duq/inbox/v1/input.proto` declares `Input` with the four string fields. The adapter creates the stream
`DUQ_INBOX` (subject `duq.inbox`, file storage, work-queue retention) and the durable consumer `core` (explicit
acknowledgement, at most one unacknowledged message). `Put` publishes with the header `Duq-Request-Id` equal to the
origin and returns when the server has stored the message. A dropped message is terminated and logged as
`input dropped` at the level `ERROR`. A handled message is acknowledged right after the append, so no message is held
while a turn runs. Timers that belong to the library and are left at their defaults: the wait for a publish
acknowledgement, the consumer's acknowledgement wait, the reconnect wait.

### D-9. Ports declared without an adapter

```go
package memory
type Fact struct { Text string }
type Memory interface {
    // Retain stores what was said for later recall.
    Retain(ctx context.Context, content string) error
    // Recall returns the facts that bear on the query.
    Recall(ctx context.Context, query string) ([]Fact, error)
}

package tools
type Tool struct {
    Name        string
    Description string
    InputSchema json.RawMessage // JSON Schema, as in MCP
}
type Result struct {
    Content string
    IsError bool
}
type Provider interface {
    // List returns the tools of the provider.
    List(ctx context.Context) ([]Tool, error)
    // Call runs the tool with the arguments.
    Call(ctx context.Context, name string, arguments json.RawMessage) (Result, error)
}

package tasks
type Delegate interface {
    // Send hands a task to the remote agent and returns the task's identifier. The outcome arrives as an input.
    Send(ctx context.Context, agent, text string) (id string, err error)
    // Cancel asks the remote agent to stop the task.
    Cancel(ctx context.Context, id string) error
}
```

Nothing calls them in this change. Their first capability may change them by its own spec.

### D-10. The application: `internal/agent`

`agent.New(log, eng, journal, inbox, channels...)` and `(*Agent).Run(ctx) error`, called by the core in place of
today's runner, poller and consumer. `Run` returns the first error; that stops the core.

- **State** is folded from the journal and held in memory by one goroutine, the runner: the open turns (inputs
  without `answer.delivered`) in `seq` order, each with what the journal says about it; the context; the latest
  session; the last `seq` read. `turn.started` adds the user message of its input to the context; `model.replied`
  adds the model message and sets the session. The runner changes its state only by reading the journal: after every
  `Append` of its own and on every wake-up it calls `Read(last)` and folds the result.
- **Start.** `Read(0)`; then, for every open turn that has `turn.started` and no `turn.finished`, append
  `turn.finished` with the error `the core restarted.`
- **Intake.** One goroutine per channel runs `Receive` and puts every message into the inbox with the origin
  `<channel name>:<message ID>`. One goroutine runs `Consume`: an input whose channel the agent does not have returns
  `inbox.ErrInvalid`; otherwise it appends `input.received`, treats `ErrDuplicate` as done, and wakes the runner
  through a channel of capacity one, without blocking.
- **Runner.** While there is an open turn, it takes the oldest. Not finished: append `turn.started`; call
  `Engine.Step` with the system text, the context and the session; on a reply append `model.replied` and
  `turn.finished` together, on an error append `turn.finished` with the error text; when its context has ended,
  append nothing and return. Finished: send `Message.Text()` of the reply, or `Turn failed: <error>`, through the
  channel of the input; on success append `answer.delivered`; on failure write the log line `send failed` and stop
  until the next wake-up. With no open turn it waits for a wake-up or the end of the context.
- **System text**, the file `internal/agent/system.md`, embedded:

  ```
  You are Duq, the personal AI assistant of one person, your owner. You talk with your owner in a messenger.
  Answer in the language of your owner's last message. You have no tools yet: when a request needs one, say so.
  ```

- Every log line of a turn carries `request_id` equal to the origin of its input.
- Log lines at the level `INFO` that mark the two ends of a turn: `input received` when the input is in the journal,
  `answer delivered` when `answer.delivered` is appended.
- `(*Agent).Start(ctx)` does the start step above and is called before the HTTP listener opens; `Run` follows it. The
  inbox adapter has `New(js, log)` and `Open(ctx)`, which creates the stream and the consumer; the core calls `Open`
  and then `Run` once the bus has connected, so that an unreachable bus does not stop the core.

### D-11. The core, its configuration and its commands

- Core variables: `DUQ_ENGINE` (adapter name), `DUQ_ENGINE_MODEL`, `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR` replace
  `DUQ_ENGINE_NODE`. The core creates `DUQ_ENGINE_DIR` at start. The node's three `DUQ_NODE_ENGINE*` are removed.
- `duq login` reads the three engine variables it needs, calls `Adapter.Login` with the process's standard streams
  and maps an error to `duq: <error>`; an executable that cannot be started is reported with `DUQ_ENGINE_COMMAND`.
- `Dockerfile`: the last stage is `gcr.io/distroless/base-debian12:nonroot`, pinned by digest, because the runtime
  needs the C library; it holds the empty directory `/var/lib/duq/engine` owned by the user `nonroot`, so that the
  volume mounted there is writable.
- `compose.yaml`, service `duq`: `DUQ_ENGINE` and `DUQ_ENGINE_MODEL` from `.env`; `DUQ_ENGINE_COMMAND` fixed to
  `/opt/duq/engine/runtime`; `DUQ_ENGINE_DIR` fixed to `/var/lib/duq/engine`; a read-only bind mount of
  `${DUQ_ENGINE_RUNTIME:?}` at `/opt/duq/engine/runtime` with `create_host_path: false`; the volume `engine-data` at
  `/var/lib/duq/engine`.
- `.env.example`: `DUQ_ENGINE=antigravity`, `DUQ_ENGINE_MODEL=gemini-4-neon-high`, `DUQ_ENGINE_RUNTIME=/usr/local/bin/agy`
  with a comment that it is the path of the runtime's executable on the host.
- `README.md`: install the runtime on the server; `docker compose up -d --wait`; sign in once with
  `docker compose exec -it duq duq login`; the node steps as today without the engine sentences.
- `AGENTS.md`: the repository table follows D-2; the allowed setup steps become "`docker compose up`, the two node
  install commands, one `.env` file, the engine runtime's own installation on the server and `duq login`".
- `buf.yaml`: `breaking.ignore_only.FILE_NO_DELETE` names `proto/duq/node/v1/turn.proto`.

### D-12. Doubles

- **Engine double** (`test/doubles/antigravity`): an ACP agent as today, plus: `login` as its first argument prints
  `signed in`, creates the file `signed-in` in `$HOME` and exits; `acp` reads the agent file named by `--agent` under
  `$HOME/.gemini/config/agents/`. In a prompt the last text block is the message it acts on; every earlier block that
  is not a history block, and every `user` line of a history block, is recorded as an earlier user message of the
  session. The prompt response carries the usage 100 and 10. Special messages: `!history`, `!hold <name>`, `!act`,
  `!fail`, `!exit` as today, with `!history` over the recorded user messages; `!system` answers the text after
  `# Instructions` of its agent file; `!tools` answers the entries of `tools` joined by `|`, or `none`; `!account`
  answers `signed in` when the file `signed-in` exists, otherwise `signed out`. Every answer starts with `echo: `.
- **Telegram double**: as today, plus a way for a test to make the next `sendMessage` fail with HTTP 502.

### D-13. Checks

- **Linter.** The `depguard` rules are rewritten to A-3. Added linters, not applied to test files and `test/`:
  `interfacebloat` (max 5), `cyclop` (max 12), `gocognit` (reports above 20), `funlen` (60 lines, 40 statements),
  `gochecknoglobals`. `internal/version.Revision` keeps a `//nolint:gochecknoglobals` with its reason: the linker
  sets it.
- **Scenario check**, `test/spec/scenarios_test.go`, the test `TestEveryScenarioIsExecutedByATest`. It reads
  `openspec/specs/*/spec.md` and `openspec/changes/<name>/specs/**/spec.md` for every `<name>` other than `archive`;
  a requirement named in a delta under `MODIFIED` or `REMOVED` replaces or removes the requirement of the same name in
  the main spec of that capability. For every scenario title that does not start with `Pipeline:` the expected name
  is `Test` plus, for each word of the title split at spaces, the word without characters other than letters and
  digits and with its first letter in upper case. It lists the top-level functions of every `*_test.go` under
  `test/` with `go/parser` and fails with the names that are missing.
- **Channel conformance suite**, in `test/conformance` next to the engine suite: one harness per channel adapter,
  which builds the adapter against its platform double and lets a test deliver a message and read what was sent; the
  tests use the harnesses only.

### D-15. The repository holds the product only

- `.agents/skills/` and `.claude/skills/` are removed from the repository and listed in `.gitignore`: they are
  generated. `AGENTS.md` names the command that creates them:
  `npx --yes @fission-ai/openspec@2.4.1 init --tools antigravity,claude`.
- `openspec/changes/archive/` is removed from the repository and listed in `.gitignore`: the requirements of an
  archived change live in `openspec/specs/` and its text in the git history.
- `openspec/specs/.gitkeep` is removed.
- `test/e2e/fakesystemctl` moves to `test/doubles/systemctl`, next to the other doubles.
- The files stay on the developer's disk where a tool still uses them; only tracking ends.

### D-14. `docs/capabilities.md` follows the architecture

- Ordered: `architecture` is added with the order 2 and the status `in-progress`; the row `task-board` is removed.
- Removed rows: `message-queue` (the text turn already does it), `people`, `family-and-friends`.
- Changed rows: `group-chats` reads "Duq takes part in a group chat when its owner addresses it"; `live-answer`
  reads "The answer appears as it is written; the model's thinking is shown briefly"; `long-term-memory` takes over
  `forgetting`, which is removed; `external-connectors` reads "The owner connects an MCP server by its address and
  Duq uses its tools"; `self-change` and `releases` read as before with the note that they are a separate system
  reached through `delegated-tasks`; `observation` stays.
- Added rows, all `planned`:

| Group | ID | The user observes |
|---|---|---|
| Conversation | `context-compaction` | A conversation of any length continues; old parts are summarised by Duq itself |
| Tools | `tool-search` | Duq finds the right tool among any number of connected ones |
| Tools | `skills` | Duq follows a skill in the Agent Skills format |
| Tools | `delegated-tasks` | Duq hands a task to a system with its own agents and reports its outcome |
| Tools | `task-tracker` | Large tasks live on a board the owner and Duq both see; Duq leads them to the end |
| Engines | `engine-native` | Duq runs on its own engine with a model called by API |
| Engines | `engine-claude` | Duq runs on the Claude Agent SDK by subscription |
| Operation | `telemetry` | The owner and Duq see what Duq does and where it fails |

- The introduction gains one line: a tool capability is delivered by connecting an MCP server, not by code in this
  repository, unless its change says otherwise.

## Risks / Trade-offs

- [The sign-in file may be kept under the CLI settings directory, so that `login` without `--cli_dir_name` and `acp`
  with it see different files] → The production check signs in once and sends a message; if the turn fails as
  signed out, the adapter drops `--cli_dir_name` and writes its settings to the default directory. Only D-5 changes.
- [`AGY_CLI_AUTO_COMPACT_OVERRIDE=100%` is accepted by the runtime, but that it never compacts at that value is not
  proven] → Compaction by the vendor would not be visible to the owner; the capability `context-compaction` sets its
  own threshold far below it.
- [A runtime update changes the agent file format or a flag] → The engine conformance suite cannot see it, since it
  runs against the double; the production check after each runtime update does.
- [About 5 000 tokens of the vendor's scaffold and one service tool, `manage_task`, remain in every call] →
  Accepted; the permission rejection covers the tool.
- [The whole journal is read at start and the whole conversation is held in memory] → Text only; bounded by
  `context-compaction`.
- [A deployment during a turn fails that turn] → As today for a node restart; the owner sees
  `Turn failed: the core restarted.`

## Migration Plan

1. On the production server, before the push: set `DUQ_ENGINE`, `DUQ_ENGINE_MODEL`, `DUQ_ENGINE_RUNTIME` in `.env`
   and remove `DUQ_ENGINE_NODE` and the three `DUQ_NODE_ENGINE*`.
2. Push; the pipeline deploys. The migration drops `turns` and `sessions`.
3. On the server: `docker compose exec -it duq duq login`; the owner completes the sign-in.
4. Delete the stream `DUQ_TURNS` once with the NATS command-line client.
5. Run the production scenario.

There is no way back for the data: a fault is fixed by a following change.

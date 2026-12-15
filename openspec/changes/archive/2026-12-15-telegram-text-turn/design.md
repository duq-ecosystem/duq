# Design

## Context

`foundation` gave the core (P-1), Postgres (P-2), NATS (P-3), and the node (P-4), with one request on the bus. This
change adds the first user-visible path through all four: Telegram → core → bus → node → engine runtime and back.
The protocol between core and node is the target one (commands, durable outcome events, progress deltas), so that
`live-answer`, `stop-and-steer`, and further adapters add to it and do not replace it.

Facts verified by running the tools (Antigravity CLI 1.5.30):

- `agy acp` is an Agent Client Protocol server on stdio (JSON-RPC, one message per line). `initialize` reports
  `loadSession: true`. `session/new {cwd, mcpServers: []}` returns `sessionId`. `session/prompt` streams
  `session/update` notifications — `agent_thought_chunk`, `agent_message_chunk`, `tool_call`, `tool_call_update`,
  `usage_update`, `session_info_update`, `available_commands_update`, `config_option_update` — and returns
  `{stopReason: "end_turn"}`.
- `session/set_config_option {sessionId, configId: "model", value: "gemini-4-neon-high"}` selects the model; the
  values are the identifiers printed by `agy models`.
- A second `agy acp` process continues a session with `session/load {sessionId, cwd, mcpServers: []}`; it replays
  the history as `session/update` notifications before it answers. An unknown session answers with the JSON-RPC
  error `-32002` `Session not found: <id>`.
- With `--cli_dir_name=<name>` the CLI keeps its settings in `~/.gemini/antigravity-cli/<name>/settings.json` and
  still uses the account's login.
- With `{"toolPermission": "strict"}` in that file every tool, reading included, sends
  `session/request_permission` with the options `{optionId: "allow", kind: "allow_once"}` and
  `{optionId: "deny", kind: "reject_once"}`. After `deny` the tool call fails and the prompt returns
  `end_turn` with no `agent_message_chunk` at all.
- Without that setting the runtime runs commands it considers safe (`echo hi`) and reads files without asking, and
  with the account's own `toolPermission: always-proceed` it runs every command. This is why the adapter owns its
  settings directory.
- The file `test/doubles/agy/testdata/recorded.jsonl` is the transcript of one real session (a rejected tool, a
  plain answer, an unknown session), with the working directory replaced by `/work`.

## Goals / Non-Goals

Goals: the scenarios of the spec; a turn outlives a restart of the core; no message is lost between Telegram and
Postgres; the engine interface carries streaming from the first day.

Non-goals: everything under "Deliberately absent" in the proposal.

## Decisions

### D-1 Layout

| Path | Contents |
|---|---|
| `internal/migrations` | `*.sql` goose migrations, embedded; `Up(ctx, pool)` |
| `internal/telegram` | Telegram client: polling loop, `Send`, the splitter |
| `internal/turns` | Tables `turns` and `sessions`, the turn state table, the runner |
| `internal/engine` | The engine interface, `Event`, `ErrSessionLost`, `Config` |
| `internal/engine/registry` | The adapter registry (its own package: it imports the adapters, which import `internal/engine`) |
| `internal/engine/agy` | The Antigravity CLI adapter |
| `internal/node` | Gains the turn responder |
| `proto/duq/node/v1/turn.proto` | New bus messages |
| `test/doubles/telegram` | The Telegram double (Go package used by tests) |
| `test/doubles/agy` | The engine double: a `main` package built as the executable `agy` |
| `test/conformance` | The engine conformance suite |

Dependency rules added to `depguard`: `internal/telegram` and `internal/turns` are imported only by
`internal/core`; `internal/engine/...` only by `internal/node` and tests; `internal/turns` does not import
`internal/telegram` (the core wires them through interfaces declared in `internal/turns`).

### D-2 Configuration

Added to `.env.example` (one file, read by compose for the core and by the node's unit):

```
# Token of the bot, from @BotFather.
DUQ_TELEGRAM_BOT_TOKEN=0:change-me-change-me-change-me-chang
DUQ_TELEGRAM_API_URL=https://api.telegram.org
# Numeric Telegram user identifier of the owner; only this user is served.
DUQ_TELEGRAM_OWNER_ID=0
# Seconds Telegram holds a getUpdates call open when there is nothing to deliver.
DUQ_TELEGRAM_POLL_TIMEOUT=50
# Name of the node that runs the model; equals DUQ_NODE_NAME of that node.
DUQ_ENGINE_NODE=server
# Engine adapter of this node and the model it uses (for agy: an identifier printed by `agy models`).
DUQ_NODE_ENGINE=agy
DUQ_NODE_ENGINE_MODEL=gemini-4-neon-high
# Absolute path of the directory the engine works in; the node creates it.
DUQ_NODE_ENGINE_DIR=/var/lib/duq-node
```

`compose.yaml` passes the five core variables to the service `duq` with `${VAR:?}`. The core's struct gains
`TelegramToken`, `TelegramAPIURL` (`url.URL`), `TelegramOwnerID` (`int64`), `TelegramPollTimeout` (`int`, seconds),
`EngineNode`; the node's struct gains `Engine`, `EngineModel`, `EngineDir`. The node creates `EngineDir` with
`os.MkdirAll(dir, 0o700)`.

### D-3 Libraries

| Library | Version | Use |
|---|---|---|
| `github.com/pressly/goose/v3` | v3.30.2 | Migrations, `goose.NewProvider` with the embedded `fs.FS` and `database/sql` over `pgx/v5/stdlib` |
| `github.com/mymmrac/telego` | v1.14.0 | Typed Bot API client: `GetMe`, `GetUpdates`, `SendMessage`; `telego.WithAPIServer` |
| `github.com/cenkalti/backoff/v5` | v5.0.3 | The pause between failed `getUpdates` attempts |
| `github.com/coder/acp-go-sdk` | v0.20.0 | Agent Client Protocol client side |
| `github.com/nats-io/nats.go/jetstream` | with nats.go v1.56.0 | The stream and the consumer of D-5 |

telego's own polling helper is not used: it confirms an update before the handler has stored it.

### D-4 Tables

One migration, `internal/migrations/0001_turns.sql`:

```sql
-- +goose Up
CREATE TABLE sessions (
    chat_id        bigint PRIMARY KEY,
    engine_session text   NOT NULL
);

CREATE TABLE turns (
    update_id   bigint      PRIMARY KEY,
    chat_id     bigint      NOT NULL,
    text        text        NOT NULL,
    state       text        NOT NULL CHECK (state IN ('queued', 'running', 'finished', 'delivered')),
    instance    text,
    answer      text,
    error       text,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX turns_open ON turns (chat_id, update_id) WHERE state <> 'delivered';
```

No down migration: the schema only moves forward. `update_id` is the turn identifier everywhere (bus, logs).

State table (A-6), the only transitions, each one `UPDATE ... WHERE update_id = $1 AND state = <from>` in a
transaction; a transition that updates no row is not an error — the event that asked for it was a repeat:

| From | To | When | Also sets |
|---|---|---|---|
| — | `queued` | An accepted update is stored (`INSERT ... ON CONFLICT (update_id) DO NOTHING`) | |
| `queued` | `running` | The runner picks the turn, before it sends the command | `instance = NULL` |
| `running` | `queued` | The command got no responder, or the core starts and finds `instance IS NULL` | |
| `running` | `running` | The node accepted the command | `instance` |
| `running` | `finished` | A `TurnDone` event arrives; or a `NodeReady` event names another instance | `answer` or `error`; a done event with a session upserts `sessions`, a lost-session outcome deletes the chat's row |
| `finished` | `delivered` | Every message of the outcome was sent | |

### D-5 Bus contract

`proto/duq/node/v1/turn.proto`:

```proto
// TurnCommand asks a node to run one turn. session is empty for the first turn of a chat.
message TurnCommand {
  int64 turn_id = 1;
  string session = 2;
  string text = 3;
}

// TurnAccepted is the node's reply to a TurnCommand it will run or is already running.
message TurnAccepted {
  string instance = 1;
}

// TurnDelta is one chunk of progress of a running turn.
message TurnDelta {
  enum Kind {
    KIND_UNSPECIFIED = 0;
    KIND_THOUGHT = 1;
    KIND_TEXT = 2;
  }
  Kind kind = 1;
  string text = 2;
}

// TurnDone is the outcome of a turn.
message TurnDone {
  enum Outcome {
    OUTCOME_UNSPECIFIED = 0;
    OUTCOME_ANSWERED = 1;
    OUTCOME_FAILED = 2;
    OUTCOME_SESSION_LOST = 3;
  }
  int64 turn_id = 1;
  Outcome outcome = 2;
  string session = 3;
  string text = 4;
  string error = 5;
}

// NodeReady is published by a node each time it becomes ready.
message NodeReady {
  string name = 1;
  string instance = 2;
}
```

| Subject | Kind | From → to | Message |
|---|---|---|---|
| `duq.node.<name>.turn` | request/reply, core NATS | core → node | `TurnCommand` → `TurnAccepted` |
| `duq.turn.<turn id>.delta` | publish, core NATS | node → anyone | `TurnDelta` |
| `duq.turn.<turn id>.done` | JetStream publish | node → core | `TurnDone` |
| `duq.node.<name>.ready` | JetStream publish | node → core | `NodeReady` |

All four carry `Duq-Request-Id`; for a turn it is the decimal turn identifier.

Stream `DUQ_TURNS`: subjects `duq.turn.*.done` and `duq.node.*.ready`, file storage, retention
`WorkQueuePolicy` (a message is removed when the core's consumer has acknowledged it, so the stream needs no age or
size limit). `bus.EnsureTurnStream` creates it with `CreateOrUpdateStream`; the core calls it at start and the node
calls it before every `NodeReady`, so neither depends on the other having run first. The core also creates one
durable pull consumer `core` with
`AckExplicitPolicy` and `MaxAckPending: 1`, read with `consumer.Consume`. The handler acknowledges a message after
its database transaction committed. The node publishes with `js.Publish` (waits for the stream's acknowledgement);
a failed publish makes the node write `duq-node: <error>` and exit with code 1 — systemd starts it again (D-8 of
`foundation`).

`instance` is 16 random bytes in hex, made once per node process.

Node side of a `TurnCommand`: reply `TurnAccepted{instance}`; if the turn identifier is already known to this
process, do nothing more; otherwise remember it and run the turn in a goroutine: `engine.Turn`, each event
published as `TurnDelta`, then `TurnDone` (`OUTCOME_ANSWERED` with session and text; `OUTCOME_SESSION_LOST` when the
error is `engine.ErrSessionLost`; otherwise `OUTCOME_FAILED` with the error text). The set of known turn
identifiers lives in process memory on purpose: it describes turns of this process only.

The node publishes `NodeReady` at the place where `foundation` writes the `ready` line, before that line.

### D-6 The runner

`internal/turns.Runner` is one goroutine that owns all decisions; everything else sends it a signal on a channel.

Signals: `stored(chat)` from the poller after its insert committed; `done(TurnDone)` and `ready(NodeReady)` from the
JetStream consumer; `accepted(turn, instance)` and `noResponder(turn)` from the goroutine that sent a command;
`start` once at start.

On every signal the runner first applies the signal's transition (D-4), then calls `advance(chat)` for the chat
concerned (`start` and `ready`: for every chat with a turn that is not `delivered`):

1. Deliver: for each `finished` turn of the chat in `update_id` order, send the outcome (D-7) and mark it
   `delivered`. A failed send is logged as `telegram send failed` and stops `advance` for this chat; the turn stays
   `finished` and is tried again on the chat's next signal and at the next start.
2. Dispatch: if the chat has no `running` turn and has a `queued` one, mark the oldest `running` and send
   `TurnCommand` with the chat's session from `sessions` in a goroutine that reports `accepted` or `noResponder`
   (`nats.ErrNoResponders`). Any other request error is reported like `noResponder`. A `noResponder` puts the turn back
to `queued` and does not dispatch again by itself — that would spin without a node; the turn is dispatched by the
next `ready`. The runner counts `ready` events to notice one that arrived while the command was in flight.

A database error in the runner or the poller stops the core with exit code 1. A stream message that cannot be
decoded is logged as `stream message dropped` and terminated (`msg.Term`), so that it does not block the events
behind it.

At `start`, before `advance`: every `running` turn with `instance IS NULL` goes back to `queued`.

On `ready{name, instance}` for the node `DUQ_ENGINE_NODE`: every `running` turn whose `instance` is set and differs
becomes `finished` with the error `the node restarted.`; then `advance` for all open chats, which also dispatches
what was waiting for the node.

On `done`: `OUTCOME_ANSWERED` stores the answer and the session; `OUTCOME_FAILED` stores the error;
`OUTCOME_SESSION_LOST` stores the error `the conversation was lost; the next message starts a new one.` and deletes
the chat's session. A done event for a turn that is not `running` changes nothing and is acknowledged.

Known limit, accepted: when the node machine disappears and never returns, its running turn stays `running` and the
chat waits. Stopping a turn belongs to `stop-and-steer`.

### D-7 Telegram

Start: `GetMe`. A 401 or 404 answer makes the core exit with `duq: DUQ_TELEGRAM_BOT_TOKEN: <telegram error>`; any
other failure is retried by the polling loop below, so a Telegram outage at start does not stop the core.

Polling loop, one goroutine: `GetUpdates{Offset: next, Timeout: DUQ_TELEGRAM_POLL_TIMEOUT, AllowedUpdates:
["message"]}`. For each update, in order: classify, act, then `next = update_id + 1`. The next call confirms
everything before `next` to Telegram, so an update is confirmed only after its turn is stored. `next` is not stored:
after a restart Telegram delivers the unconfirmed updates again and `ON CONFLICT DO NOTHING` drops the repeats.

A failed `GetUpdates` (network error or a status other than 401) is retried through
`backoff.Retry(ctx, op, backoff.WithBackOff(backoff.NewExponentialBackOff()), backoff.WithMaxElapsedTime(0))` — the
library's default exponential pause, no limit of attempts — and each failure is logged as `telegram poll failed`. A
401 is a permanent error (`backoff.Permanent`): the core exits with code 1.

Classification of an update:

| Update | Action |
|---|---|
| `message.from.id` is the owner, `message.chat.type` is `private`, `message.text` is not empty | Insert the turn, signal `stored` |
| Owner, private, no text | `SendMessage` `Only text messages are supported.`; a failed send is logged and the update is still confirmed |
| Anything else | Log `update ignored` with `update_id` |

Sending an outcome: the text is the answer, or `Turn failed: ` plus the error. `SendMessage{ChatID, Text}` with no
parse mode and no entities, once per piece of `Split(text, 4096)`. `Split` counts UTF-16 code units
(`unicode/utf16`), cuts after the last `\n` inside the limit, else at the limit, and moves the cut one unit back
when it would fall inside a surrogate pair.

`/health` is unchanged.

### D-8 The engine interface and the agy adapter

```go
// Package engine is the only way the node talks to a model runtime (A-11).
package engine

// Event is one chunk of progress of a turn.
type Event struct {
    Kind EventKind // Thought or Text
    Text string
}

// ErrSessionLost reports that the runtime no longer has the session.
var ErrSessionLost = errors.New("session lost")

// Engine runs turns in sessions of one model runtime.
type Engine interface {
    // Turn sends text into the session and returns the session identifier and the whole answer. An empty session
    // starts a new one. emit is called for every chunk, in order, before Turn returns. Turns of different sessions
    // may run at the same time; the caller never runs two turns of one session at once.
    Turn(ctx context.Context, session, text string, emit func(Event)) (newSession, answer string, err error)
    // Close stops the runtime.
    Close() error
}

// New returns the adapter registered under name.
func New(name string, cfg Config) (Engine, error)

// Config is what every adapter gets.
type Config struct {
    Model string
    Dir   string
}
```

The registry is a map from name to constructor in `internal/engine/registry`; an adapter is added by one line
there. `registry.Names()` lists the registered names for the conformance suite. `Config` also carries the node's
logger. `Turn` returns the session identifier also with an error, when the session was opened before the failure.

Adapter `agy` (`internal/engine/agy`): before it starts the runtime it writes `{"toolPermission":"strict"}` to
`<os.UserHomeDir()>/.gemini/antigravity-cli/duq/settings.json` (directory mode 0700, file mode 0600, replacing the
file). Then one child process `agy acp --cli_dir_name=duq`, found through `PATH`, with working directory `Dir`,
started on the first turn and shared by all sessions. The adapter speaks through
`acp.NewClientSideConnection`. After `initialize`:

The node's systemd unit sets `User=root`, so systemd gives the service `HOME=/root`; without it a system service
has no `HOME`, and neither `os.UserHomeDir()` nor the runtime's own login lookup works. The deployment job runs
`duq-node install` instead of `systemctl restart`, so a changed unit reaches the server with the deploy that
changes it.

- New session: `session/new {cwd: Dir, mcpServers: []}`, then `session/set_config_option {configId: "model", value:
  Model}`.
- A session this process has not opened yet: `session/load {sessionId, cwd: Dir, mcpServers: []}`, then the same
  `set_config_option`. Updates that arrive before `session/load` returns are the replayed history and are dropped.
  JSON-RPC error `-32002` becomes `engine.ErrSessionLost`.
- Turn: `session/prompt` with one text block. `agent_thought_chunk` → `Event{Thought}`, `agent_message_chunk` →
  `Event{Text}`; the answer is the concatenation of the text chunks. Other updates are ignored.
- `RequestPermission`: select the option whose kind is `reject_once`, and mark the turn. A marked turn that ends
  with no text returns the error `the model tried to use a tool; tools are not available yet.`; an unmarked turn
  that ends with no text returns the error `the engine returned no text.`
- The client declares no capabilities; the file and terminal methods of `acp.Client` return an error.
- When the child exits, every running turn returns an error that carries the child's exit status, and the next turn
  starts a new child (every session is then loaded again).
- The child's standard error goes to the node's log as lines `engine stderr`.

### D-9 Test doubles

**Telegram double** (`test/doubles/telegram`): an `httptest` server that implements `getMe`, `getUpdates`, and
`sendMessage` under `/bot<token>/`. `getUpdates` holds the request until the test adds an update or the request's
context ends, then answers every update with an identifier at or above `offset`. The test API: `Add(update)`,
`AddTwice(update)` (delivers the same update in two answers), `FailNext(status)`, `RejectToken()`,
`Sent() <-chan Message` (every recorded `sendMessage`, in order). No call waits by time.

**Engine double** (`test/doubles/agy`, built by the tests as an executable named `agy` and put first in `PATH`): an
ACP agent written with the agent side of `acp-go-sdk`, shaped after the recorded session of the real runtime
(`test/doubles/agy/testdata/recorded.jsonl`, the transcript of one real turn, kept for reference). It stores the
prompts of each session in `<FAKE_AGY_STATE>/<session>.json`, written before a prompt is answered, so a new process
can load a session; `session/load` of an unknown file answers `-32002`. Behaviour per prompt as listed in the spec
(`Tests use doubles ...`); in detail: the answer is sent as two text chunks; `!hold <name>` blocks on opening the
FIFO `<FAKE_AGY_STATE>/<name>` for reading, which the test releases by writing to it; `!act` sends
`session/request_permission` with the two options of the real runtime and, like the real runtime, ends the turn
with no text when the answer is `deny`, and answers `allowed` otherwise; `!fail` answers the prompt with a JSON-RPC
error; `!exit` exits with status 3. The double refuses to start unless its arguments are exactly `acp
--cli_dir_name=duq`.

### D-10 Tests

- `test/conformance`: `func TestMain` builds the doubles; each scenario of the spec requirement "Every engine adapter
  passes one conformance suite" is one test function that loops over `engine.Names()` with `t.Run(name, ...)` and
  gets its engine from a table `doubles` in that package that maps an adapter name to the preparation of its double
  (for `agy`: the `PATH` and `FAKE_AGY_STATE`). An adapter without an entry in `doubles` fails the suite.
- `test/e2e`: the existing harness starts the core with the Telegram double's URL and the node with the engine
  double; one test per scenario. Scenarios that restart a process use the harness's stop (SIGTERM, wait for exit)
  and start. A test waits only on events: the double's `Sent()` channel, a process's log line, a bus message.
- `test/compose`: the Telegram double listens on all interfaces; the core container reaches it at the address of
  the Docker bridge gateway (`docker network inspect bridge`, field `Gateway`).
- Every existing `foundation` test keeps passing; its harness adds the new variables.

### D-11 Documents

- `docs/architecture.md`: in "Connections" replace the Telegram row with `P-1 → Telegram Bot API, HTTPS, long
  polling`; fix the diagram's arrow the same way; in A-7 add that the queue is the table `turns`; in A-8 name the
  subjects of D-5; "Planned later" unchanged.
- `AGENTS.md`: add the new paths to the structure table; in "Never", extend the setup-step rule with "and the
  engine runtime's own installation and login on the node's machine".
- `README.md`: the Telegram variables; how to get the bot token and the owner's identifier; "install the
  Antigravity CLI on the node's machine and sign in as root" before the node commands.
- `docs/capabilities.md`: status of `telegram-text-turn`.

### D-12 Timers and limits of other software in this change

| Where | What | Value |
|---|---|---|
| Telegram, `getUpdates` | Long-poll hold | `DUQ_TELEGRAM_POLL_TIMEOUT` |
| `backoff.NewExponentialBackOff` | Pause between failed `getUpdates` calls | Library defaults: 500 ms growing by 1.5 to 60 s |
| telego HTTP client | Request timeout | Set to the poll timeout plus 10 s for `getUpdates`; library default otherwise |
| JetStream consumer `core` | `AckWait` | Server default (30 s); a handler runs one database transaction |
| `nats.go` JetStream API calls (`CreateOrUpdateStream`, `CreateOrUpdateConsumer`, publish) | Request timeout | Library default (5 s) |
| `acp-go-sdk` connection | Drain wait when the connection closes | Library default |

No timer of our own is added.

## Risks / Trade-offs

- A crash of the core between a successful `sendMessage` and the transition to `delivered` sends that message again
  after the restart. Chosen over the opposite risk of losing an answer.
- A failed `sendMessage` is retried only on the chat's next signal or at the next start, not by a timer.
- With every tool rejected the model cannot look anything up; a question that makes it reach for a tool ends as a
  failed turn. Tools arrive with their own capabilities and `owner-approval`.
- The adapter depends on where the runtime keeps its settings; a runtime update that moves the file would let
  tools run. The conformance suite cannot see this; the production check of task 6.3 includes one prompt that asks
  for a command and must end as a failed turn.
- The engine double follows a recorded session of one runtime version; a protocol change of the runtime is found by
  the production scenario, not by the pipeline.

## Migration Plan

1. Server, once: install the Antigravity CLI for root and sign in; add the new variables to `/opt/duq/.env` (token
   and owner identifier from the previous installation's settings).
2. Push; the pipeline deploys. The core migrates the database at start.
3. The owner writes to the bot (scenario "Pipeline: production answers an owner message").

Rollback: deploy the previous commit; the new tables stay and are unused.

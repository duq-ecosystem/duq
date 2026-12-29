# delegated-tasks Specification

## Purpose

Duq delegates tasks to connected external Agent2Agent (A2A) agent systems behind the unified connector list and approval gate (`A-12`, `A-17`, `A-19`), streaming `input-required` prompts and terminal task outcomes into the journal without polling (`A-7`, `A-18`).

## Requirements

### Requirement: An A2A agent system is connected behind the unified connector list
Duq SHALL detect an A2A server at an `https://` address via `<address>/.well-known/agent-card.json` (falling back to origin `/.well-known/agent-card.json` on 404) using `github.com/a2aproject/a2a-go/v2` (`A-17`, `A-19`). Valid Agent Cards SHALL persist `transport = "a2a"` and introduce the agent's name. HTTP 401/403 SHALL report `Refused` for `/key` and `#token=`, while non-A2A `streamable-http` endpoints SHALL fall back to MCP.

#### Scenario: The owner connects an A2A swarm service and delegates a task
- **GIVEN** the production installation and a live A2A agent service (`duq-swarm`) reachable at an `https://` address
- **WHEN** the owner connects the service, approves its connection, and asks Duq to delegate or inspect tasks on it
- **THEN** `/connectors` lists the service with its tools `send_task`, `get_task`, `list_tasks`, and `cancel_task`, Duq inspects or delegates tasks according to their approval states, and Duq reports the outcome in the chat

#### Scenario: Pipeline: An https address serving an A2A Agent Card connects as transport a2a and introduces itself
- **GIVEN** an `https://` server serving a valid A2A Agent Card named `Duq Swarm` at `/.well-known/agent-card.json` (in either v1.0 or v0.3 format, or mounted under a subpath whose origin serves the card)
- **WHEN** `Manager.Connect` connects the address
- **THEN** the connector is kept in `connectors.Store` as `duq-swarm` titled `Duq Swarm` with `Transport == "a2a"` and tools `send_task`, `get_task`, `list_tasks`, and `cancel_task`, while a non-A2A `https://` server without an Agent Card falls back to the MCP `connectors.Servers` adapter

#### Scenario: Pipeline: An A2A server requiring a bearer token prompts for a key and connects with same-origin headers
- **GIVEN** an A2A server that answers 401 or 403 without `Authorization: Bearer <token>`
- **WHEN** it is connected by bare address and then given its token via `/key` or `https://<host>#token=<token>`
- **THEN** the initial connection reports `Refused` and waits for a key, the token is sent in `Authorization` to the same origin, cross-origin interface URLs or responses exceeding `Body` bytes fail without leaking headers, and the connector is persisted with `Transport == "a2a"`

### Requirement: Delegated task tools run through tool discovery and the approval gate
Every connected A2A session SHALL list `send_task` (`prompt` required; optional `task_id`, `context_id`, `metadata`), `get_task` (`task_id` required, `ReadOnly: true`), `list_tasks` (optional `context_id`, `status`, `limit`, `ReadOnly: true`), and `cancel_task` (`task_id` required), and SHALL implement `connectors.Instructed`. `send_task` and `cancel_task` SHALL default to `asks` while `get_task` and `list_tasks` default to `free` (`A-12`); streaming agents SHALL use `SendStreamingMessage`.

#### Scenario: Pipeline: Streaming send_task returns on acknowledgement and get_task and cancel_task inspect and stop the task
- **GIVEN** a connected streaming A2A agent whose execution stays in `working` until released or canceled, and a non-streaming A2A agent
- **WHEN** `send_task`, `list_tasks`, `get_task`, and `cancel_task` are called
- **THEN** streaming `send_task` returns immediately upon `submitted`/`working` with `task_id` and `context_id` while `get_task` and `list_tasks` advertise `ReadOnly == true` and `Instructions()` summarizes the Agent Card, `list_tasks` and `get_task` return live state and task metadata, `cancel_task` transitions the remote task to `canceled`, and non-streaming `send_task` returns the `SendMessage` result

### Requirement: Streamed task outcomes and input-required requests arrive as journal signals without polling

An A2A session SHALL implement `connectors.Resources` for `a2a://tasks/updates`. Background streams (`SendStreamingMessage`, `SubscribeToTask`) SHALL accumulate artifacts, enqueue UTC-timestamped JSON items on `input-required`, `auth-required`, or terminal states, notify `Updated()` without polling (`A-18`, `A-7`), and on premature EOF check `GetTask` or end the session for reconnect. `Subscribe` SHALL recover active tasks via `ListTasks`.

#### Scenario: Pipeline: Background stream delivers input-required and final artifacts through a2a://tasks/updates without polling
- **GIVEN** a connected streaming A2A agent managed by `connectors/manager` with a `Signal` receiver
- **WHEN** `send_task` starts a task that later transitions to `input-required`, and `send_task` is then called with that `task_id` and a reply, after which the task emits artifact chunks and `completed`
- **THEN** `Manager` emits a signal for `a2a://tasks/updates` carrying `state: "input-required"` and the agent's question, and after the reply emits a signal carrying `state: "completed"` and the assembled artifact text

#### Scenario: Pipeline: Subscribe reattaches to active remote tasks after a core restart
- **GIVEN** a remote A2A server holding an in-flight `working` task before `Manager.Start` runs on a fresh core instance, and another server that returns `a2a.ErrUnsupportedOperation` for `ListTasks`
- **WHEN** `Manager.Start` subscribes to `a2a://tasks/updates` on both connected A2A connectors and the `working` task completes
- **THEN** the session calls `ListTasks` and `SubscribeToTask` to deliver the `completed` signal on the first connector and ignores `ErrUnsupportedOperation` without failing subscription on the second

#### Scenario: Pipeline: Queued task updates without a server timestamp stamp UTC time across restarts
- **GIVEN** two A2A sessions opened at different wall-clock times (as before and after a core restart where `seq` starts at `1`) receiving identical status updates with no server timestamp
- **WHEN** each session enqueues the update and `ReadResource` drains `a2a://tasks/updates`
- **THEN** each item carries a non-empty UTC millisecond `timestamp` (`2006-01-02T15:04:05.000Z`) and the resulting signal payloads produce distinct content hashes

#### Scenario: Pipeline: Premature A2A stream EOF recovers terminal state or ends session for resubscribe
- **GIVEN** a streaming A2A server whose SSE response closes cleanly (`io.EOF`) after emitting `working` and before emitting a terminal event — once when the remote task has already reached `completed` and once while the remote task is still `working`
- **WHEN** `send_task` or `Subscribe` consumes the truncated SSE stream
- **THEN** the session captures and enqueues the `completed` task via `GetTask` without dropping the session in the first case, and ends the session (`Ended()`) so `Manager.watch` reconnects and resubscribes in the second case

### Requirement: delegated-tasks respects package and machine boundaries
`internal/connectors/a2a` SHALL import only the Go standard library, `internal/connectors`, `internal/tools`, and `github.com/a2aproject/a2a-go/v2` (`a2a`, `a2aclient`, `a2aclient/agentcard`, plus `a2asrv` and `connectorstest` in tests), SHALL accept its `http.RoundTripper` as a value without `http.DefaultClient` or `http.DefaultTransport`, and SHALL be imported only by `cmd/duq` (`A-2`, `A-3`, `A-4`).

#### Scenario: Pipeline: The linter enforces connectors-a2a import and transport boundaries
- **WHEN** `golangci-lint run` checks `internal/connectors`, `internal/connectors/a2a`, `internal/connectors/manager`, and `cmd/duq`
- **THEN** all `depguard`, `forbidigo`, `interfacebloat`, and complexity rules pass with zero issues

### Requirement: Follow-up send_task on a terminal task continues in the same context

When `send_task` carries a `task_id` whose remote task is already in a terminal state (`ErrUnsupportedOperation` with `task.Status.State.Terminal()`), `send_task` SHALL automatically continue the message as a new task in `cmp.Or(context_id, task.ContextID)`. Any remaining `ErrUnsupportedOperation` before event delivery SHALL return an `IsError: true` tool result without failing the connector.

#### Scenario: Pipeline: Follow-up send_task on a terminal task continues in the same context
- **GIVEN** a streaming A2A agent and a unary A2A agent each holding a `completed` task with a non-empty `context_id`, plus an A2A agent returning `a2a.ErrUnsupportedOperation` for a non-terminal task
- **WHEN** `send_task` is called referencing the `completed` `task_id` to steer follow-up work, and `send_task` is called against the non-terminal `ErrUnsupportedOperation` task
- **THEN** both streaming and unary `send_task` calls create a follow-up task in the completed task's `context_id` without error, and the non-terminal `ErrUnsupportedOperation` returns an `IsError == true` tool result without a connector failure

### Requirement: Mid-turn working A2A status updates carrying alert metadata wake Duq without ending stream

When a streaming A2A server emits a non-terminal `working` `TaskStatusUpdateEvent` carrying a non-empty string `Metadata["alert"]` (such as `"token_watchdog"`), `internal/connectors/a2a` SHALL enqueue the update into `a2a://tasks/updates` and signal `Updated()` immediately while keeping the background stream open through completion (`A-18`).

#### Scenario: Pipeline: Mid-turn A2A working status update carrying alert metadata wakes a2a://tasks/updates without terminating stream
- **GIVEN** a connected streaming A2A agent that emits a normal `working` status update followed by a `working` `TaskStatusUpdateEvent` with `Metadata["alert"] == "token_watchdog"` before later completing
- **WHEN** `send_task` starts the task and `ReadResource` drains `a2a://tasks/updates` on each `Updated()` signal
- **THEN** the normal `working` update does not wake `Updated()`, the `"token_watchdog"` `working` update wakes `Updated()` immediately with its alert message and metadata, and the stream remains active to deliver the final `completed` update

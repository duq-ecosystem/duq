## MODIFIED Requirements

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

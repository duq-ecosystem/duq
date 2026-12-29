## ADDED Requirements

### Requirement: Mid-turn working A2A status updates carrying alert metadata wake Duq without ending stream

When a streaming A2A server emits a non-terminal `working` `TaskStatusUpdateEvent` carrying a non-empty string `Metadata["alert"]` (such as `"token_watchdog"`), `internal/connectors/a2a` SHALL enqueue the update into `a2a://tasks/updates` and signal `Updated()` immediately while keeping the background stream open through completion (`A-18`).

#### Scenario: Pipeline: Mid-turn A2A working status update carrying alert metadata wakes a2a://tasks/updates without terminating stream
- **GIVEN** a connected streaming A2A agent that emits a normal `working` status update followed by a `working` `TaskStatusUpdateEvent` with `Metadata["alert"] == "token_watchdog"` before later completing
- **WHEN** `send_task` starts the task and `ReadResource` drains `a2a://tasks/updates` on each `Updated()` signal
- **THEN** the normal `working` update does not wake `Updated()`, the `"token_watchdog"` `working` update wakes `Updated()` immediately with its alert message and metadata, and the stream remains active to deliver the final `completed` update

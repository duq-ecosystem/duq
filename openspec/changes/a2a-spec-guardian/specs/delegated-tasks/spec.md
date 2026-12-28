# delegated-tasks Specification Delta

## ADDED Requirements

### Requirement: Follow-up send_task on a terminal task continues in the same context

When `send_task` carries a `task_id` whose remote task is already in a terminal state (`ErrUnsupportedOperation` with `task.Status.State.Terminal()`), `send_task` SHALL automatically continue the message as a new task in `cmp.Or(context_id, task.ContextID)`. Any remaining `ErrUnsupportedOperation` before event delivery SHALL return an `IsError: true` tool result without failing the connector.

#### Scenario: Pipeline: Follow-up send_task on a terminal task continues in the same context
- **GIVEN** a streaming A2A agent and a unary A2A agent each holding a `completed` task with a non-empty `context_id`, plus an A2A agent returning `a2a.ErrUnsupportedOperation` for a non-terminal task
- **WHEN** `send_task` is called referencing the `completed` `task_id` to steer follow-up work, and `send_task` is called against the non-terminal `ErrUnsupportedOperation` task
- **THEN** both streaming and unary `send_task` calls create a follow-up task in the completed task's `context_id` without error, and the non-terminal `ErrUnsupportedOperation` returns an `IsError == true` tool result without a connector failure

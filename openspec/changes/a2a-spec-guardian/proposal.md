# Proposal: a2a-spec-guardian

## Why

1. **Terminal A2A `task_id` follow-up continuation:** In A2A v1 (`a2asrv`), once a task enters a terminal state (`completed`, `failed`, `canceled`, `rejected`), sending a follow-up `SendMessage` or `SendStreamingMessage` referencing that `task_id` returns `a2a.ErrUnsupportedOperation` (`task in a terminal state`). When Duq reviews a completed task output and steers the remote agent back to the owner's requirements via `send_task` with that `task_id`, `internal/connectors/a2a` currently treats `ErrUnsupportedOperation` as a connector failure instead of continuing a follow-up task in the completed task's `context_id`.
2. **Spec-guardian anti-drift & consult-on-doubt evaluation:** `coordinator-a2a-delegation` in `internal/evals` currently verifies consulting the owner on `input-required` choices, but does not verify that Duq rejects scope cuts / spec drift when a delegated agent drops an explicit owner requirement upon hitting an obstacle, and still contains a stale hardcoded `@builder` role string in its mock fixture.

## What Changes

- **`internal/connectors/a2a`:**
  - When `send_task` is called with a `task_id` and the remote server rejects `SendMessage` or `SendStreamingMessage` before delivering an event with `a2a.ErrUnsupportedOperation`, check `GetTask(task_id)`: if that task is in a terminal state, automatically re-send the follow-up message as a new task in `cmp.Or(req.Message.ContextID, task.ContextID)` without failing.
  - Classify `a2a.ErrUnsupportedOperation` (alongside `ErrTaskNotFound`, `ErrTaskNotCancelable`, and `ErrInvalidParams`) as an `IsError: true` application tool error rather than a transport/connector failure.
  - Clarify `send_task`'s schema and description to cover delegating tasks, replying to `input-required`/`auth-required` tasks, and steering delegated tasks back to the owner's requirements.
- **`internal/evals`:**
  - Remove the stale `@builder` role string from `CaseCoordinatorDelegation`.
  - Extend `CaseCoordinatorDelegation` so that after consulting the owner on `input-required`, the remote agent initially attempts to skip auditing rollback scripts due to an obstacle, and verify that Duq steers the delegated task back to complete the full owner specification before verifying and reporting the created `in_progress` card.

## Capabilities

- Modified Capabilities:
  - `delegated-tasks`
  - `evals`

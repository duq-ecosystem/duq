## Context

`internal/connectors/a2a` already calls `a2aclient.Client.ListTasks` internally during `Subscribe` recovery, and `github.com/a2aproject/a2a-go/v2` provides `ListTasksRequest` (`ContextID`, `Status`, `PageSize`, `IncludeArtifacts`). Exposing `list_tasks` as a read-only tool and preserving `Task.Metadata` in `taskUpdateItem` lets Duq inspect any running or recent task on `duq-swarm` (including tasks started from `duq-hub` `@swarm` mentions) and then steer or stop it by `task_id` via `send_task` or `cancel_task`.

## Goals / Non-Goals

**Goals:**
- Expose `list_tasks` (`ReadOnly: true`) on every connected A2A session with optional `context_id`, `status`, and `limit` (`1..100`) arguments.
- Surface `Task.Metadata` in `taskUpdateItem` (`json:"metadata,omitempty"`) for `get_task` and `list_tasks`.
- Keep `internal/persona/` completely untouched.

**Non-Goals:**
- Adding board-specific business logic to `duq`.

## Decisions

1. **Read-only `list_tasks` tool (`session.go`):**
   - Marked `ReadOnly: true` so `connectors/manager` defaults `list_tasks` to `free` (`Consequences == false`) alongside `get_task`, while `send_task` and `cancel_task` remain `asks`.
   - Validates `status` against standard A2A task state names (`submitted`, `working`, `input-required`, `auth-required`, `completed`, `failed`, `canceled`, `rejected`) and `limit` in `1..100`, returning `IsError: true` on invalid inputs or `a2a.ErrUnsupportedOperation` / `a2a.ErrMethodNotFound` / `a2a.ErrInvalidRequest` without failing the session.
2. **Metadata preservation (`stream.go`):**
   - `taskAccumulator` copies non-empty `v.Metadata` from `*a2a.Task` events into `taskUpdateItem.Metadata` (`omitempty`), keeping status/artifact stream events unchanged when metadata is absent.

## Risks / Trade-offs

- **[Risk] Remote A2A servers that do not implement `ListTasks`** -> `isAppCallErr` includes `a2a.ErrMethodNotFound` and `a2a.ErrInvalidRequest` alongside `a2a.ErrUnsupportedOperation`, returning an `IsError: true` tool result instead of dropping the A2A connector session.

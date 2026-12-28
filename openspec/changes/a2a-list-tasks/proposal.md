## Why

Connected A2A sessions in `duq` exposed `send_task`, `get_task`, and `cancel_task`, but offered no `list_tasks` tool to inspect active or recent tasks running on an external A2A gateway (such as tasks started asynchronously via `duq-hub` `@swarm` notifications where `task_id == card_id`) and stripped task `metadata` from `get_task` snapshots. Adding a read-only `list_tasks` tool (`ReadOnly: true`, defaulting to `free`) and surfacing task `metadata` gives Duq full direct runtime visibility and override control without touching Duq's persona.

## What Changes

- Add read-only `list_tasks` (`ReadOnly: true`, optional `context_id`, `status`, and `limit` in `1..100`) to `internal/connectors/a2a`, calling `a2aclient.Client.ListTasks` and returning compact JSON `{"tasks":[...],"total":N}` truncated at `Limits.Result`.
- Surface `metadata` (`map[string]any`, `omitempty`) on `taskUpdateItem` when a task carries metadata so both `list_tasks` and `get_task` expose card/project bindings (e.g. `card_id`, `project`, `source`).
- Refine `send_task`, `get_task`, `list_tasks`, and `cancel_task` descriptions at the A2A connector boundary to clarify direct runtime inspection, mid-turn steering, and forced cancellation without modifying `internal/persona/`.

## Capabilities

### Modified Capabilities
- `delegated-tasks`: Expose read-only `list_tasks` (`ReadOnly: true`) and task `metadata` on A2A sessions alongside `send_task`, `get_task`, and `cancel_task`.
- `self-change`: Include `list_tasks` alongside `get_task` as a `ReadOnly: true` A2A tool that defaults to `free` (`Consequences == false`) unless overridden via `SetTools`.

## Impact

- `internal/connectors/a2a/session.go`, `internal/connectors/a2a/stream.go`, `internal/connectors/a2a/a2a_test.go`.
- `internal/connectors/manager/a2a_test.go`, `internal/connectors/manager/provider_test.go`, `AGENTS.md`.
- Zero edits to `internal/persona/`.

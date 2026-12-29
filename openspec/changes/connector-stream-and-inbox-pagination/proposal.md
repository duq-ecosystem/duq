## Why

Deep audit of the MCP resource subscription loop (`internal/connectors/manager`, `internal/connectors/mcp`) and long-running A2A background task streams (`internal/connectors/a2a`) uncovered three boundary edge cases:

1. `Manager.emitResource` called `ReadResource` only once per `notifications/resources/updated` event. When a cursor-advancing inbox resource (such as `duq-hub` `board://projects/{slug}/inbox`) returns `"has_more": true` during a >100-item burst, remaining pages waited behind the cursor until a later notification arrived.
2. In `internal/connectors/a2a/stream.go`, if a reverse proxy reload or idle connection reset closed a `SendStreamingMessage` (after initial acknowledgement) or `SubscribeToTask` SSE body cleanly (`io.EOF`, `err == nil`) before any terminal task event arrived, the stream goroutine exited silently without checking `GetTask` or ending the session for `Manager.watch` reconnect/resubscribe.
3. In `internal/connectors/mcp/stream.go`, `streaming` and `acknowledging` dereferenced `params.Notifications` without nil checks and `acknowledging` appended `listTools` directly onto `params.Notifications.ResourceSubscriptions` without cloning the slice.

## What Changes

- Drain consecutive `"has_more": true` JSON pages in `Manager.emitResource` up to a bounded `maxResourcePages = 16` per read cycle so cursor-advancing MCP resources deliver bursts promptly while cursorless resources cannot loop unboundedly.
- Recover prematurely closed (`io.EOF`) non-terminal `SendStreamingMessage` and `SubscribeToTask` streams in `internal/connectors/a2a/stream.go`: poll `GetTask` once to capture races where the task just finished, and otherwise end the session (`s.end()`) so `Manager.watch` reconnects and reattaches via `Subscribe` -> `ListTasks` -> `SubscribeToTask`.
- Guard nil `params` / `params.Notifications` and clone `ResourceSubscriptions` (`slices.Clone`) in `internal/connectors/mcp/stream.go`.
- Storage impact: no database tables, columns, migrations, environment variables, or secrets change, and `internal/persona/` is untouched.

## Impact

- Modified specs: `openspec/specs/task-tracker/spec.md`, `openspec/specs/delegated-tasks/spec.md`
- Touched packages: `internal/connectors/manager`, `internal/connectors/a2a`, `internal/connectors/mcp`

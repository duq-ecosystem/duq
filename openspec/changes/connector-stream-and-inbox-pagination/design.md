## Context

`duq` connects to `duq-hub` via standard MCP resource subscriptions (`internal/connectors/manager`, `internal/connectors/mcp`) and to `duq-swarm` via A2A v1 streaming (`internal/connectors/a2a`). All three boundary fixes stay strictly inside their existing adapter packages without adding cross-package dependencies or board-specific branches (`A-3`, `A-21`).

## Decisions

1. **Bounded `has_more` page draining (`maxResourcePages = 16`)**: `emitResource` inspects JSON object payloads for `"has_more": true` and repeats `ReadResource` at most 16 times per trigger. Normal non-paginated resources (`has_more` absent or `false`) execute one read as before; buggy servers returning `"has_more": true` forever stop cleanly after 16 reads.
2. **Premature A2A SSE EOF recovery (`recoverDroppedStream`)**: Both `consumeSendStream` (once `delivered == true`) and `consumeResubscribe` return early upon receiving `terminal == true`. Reaching the end of the range loop with `streamCtx.Err() == nil` therefore means the HTTP stream closed prematurely without an error. `recoverDroppedStream` checks `fetchTerminalFallback` (`GetTask`): if the remote task is already terminal, its final update is enqueued without dropping the session; if it is still non-terminal (or `GetTask` fails), `s.end()` closes the session so `Manager.watch` reconnects and reattaches via `ListTasks` + `SubscribeToTask`.
3. **Defensive MCP subscription middleware**: `streaming` and `acknowledging` guard `params == nil || params.Notifications == nil`, and `acknowledging` clones `params.Notifications.ResourceSubscriptions` via `slices.Clone` before appending `listTools`.

## Why

Long-lived MCP `subscriptions/listen` SSE streams (`Content-Type: text/event-stream`), dynamic MCP resource additions (`notifications/resources/list_changed`), and recovered A2A task updates (`a2a://tasks/updates`) after a core restart exposed three connector reliability bugs:

1. `internal/connectors/mcp` wrapped every HTTP response body in `connectors.Bounded(resp.Body, h.body)` (`10 MiB`), including open-ended `text/event-stream` SSE responses, terminating the subscription stream with `connectors.TooLargeError` and dropping the session once cumulative keep-alives and notifications exceeded `DUQ_CONNECTORS_BODY_LIMIT`.
2. `internal/connectors/mcp` did not register `ResourceListChangedHandler` (or acknowledge `ResourcesListChanged` on `subscriptions/listen`), and `Manager.watch` in `internal/connectors/manager` did not re-read `Resources(ctx)` on `notifications/resources/list_changed`, missing newly added resources on an open session.
3. `enqueueUpdate` in `internal/connectors/a2a` left `taskUpdateItem.Timestamp` empty when the remote event carried no timestamp; after a process restart reset `s.seq` to `1`, an update with identical fields produced the same `sha256(content)[:8]` signal `Origin` in `events` and was dropped by journal deduplication.

## What Changes

- Exclude `Content-Type: text/event-stream` responses (parsed with `mime.ParseMediaType`) from `connectors.Bounded` in `internal/connectors/mcp` when `Body > 0`, matching `internal/connectors/a2a` while keeping unary JSON/HTTP responses bounded.
- Add optional `connectors.ResourcesChanged` (`ResourcesChanged() <-chan struct{}`), wire `ResourceListChangedHandler` and `ResourcesListChanged` stream acknowledgement in `internal/connectors/mcp`, and re-read `session.Resources(ctx)` in `Manager.watch` to subscribe and emit newly discovered resource URIs without closing the existing session.
- Stamp `item.Timestamp = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")` in `internal/connectors/a2a` `enqueueUpdate` whenever `item.Timestamp == ""`, keeping `events.origin` signal hashes distinct across restarts.
- Storage impact: no database tables, columns, migrations, or secrets are added or changed; `internal/persona` is deliberately untouched.

## Impact

- Modified specs: `openspec/specs/connector-hardening/spec.md`, `openspec/specs/task-tracker/spec.md`, `openspec/specs/delegated-tasks/spec.md`
- Touched packages: `internal/connectors`, `internal/connectors/mcp`, `internal/connectors/manager`, `internal/connectors/a2a`

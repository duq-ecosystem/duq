## Context

`internal/connectors/a2a` already parses `Content-Type` with `mime.ParseMediaType` and skips `connectors.Bounded` for `text/event-stream` responses (`h.body > 0 && mediaType != "text/event-stream"`), whereas `internal/connectors/mcp` unconditionally wrapped all responses in `connectors.Bounded`. Meanwhile, `github.com/modelcontextprotocol/go-sdk` v1.9.1 automatically includes `ResourcesListChanged: true` in its session-level `subscriptions/listen` request when `ClientOptions.ResourceListChangedHandler` is set and the server advertises `resources.listChanged`, acknowledging it via `SubscriptionsAcknowledgedParams.Notifications.ResourcesListChanged`. Finally, `internal/agent` deduplicates connector signals by `connector:<name>:<uri>:<sha256(content)[:8]>`, requiring queued A2A task updates without a server timestamp to stamp the wall-clock UTC timestamp so post-restart sequence `1` updates do not collide with prior runs.

## Goals / Non-Goals

**Goals:**
- Leave `text/event-stream` responses unbounded in `internal/connectors/mcp` while still enforcing `Limits.Body` (`connectors.TooLargeError`) on non-SSE responses when `Body > 0`.
- Hear `notifications/resources/list_changed` in `internal/connectors/mcp` and dynamically subscribe to newly added resource URIs in `Manager.watch` without tearing down the open session.
- Populate `taskUpdateItem.Timestamp` in UTC millisecond format (`2006-01-02T15:04:05.000Z`) in `internal/connectors/a2a` `enqueueUpdate` when `item.Timestamp == ""`.

**Non-Goals:**
- Changing `internal/persona`, database schema, or adding polling timers.

## Decisions

1. **Unbounded `text/event-stream` in `mcp/client.go` (`headers.RoundTrip`):**
   - Parse `resp.Header.Get("Content-Type")` with `mime.ParseMediaType` (standard library `mime`) and wrap `resp.Body` in `bounded` only when `h.body > 0 && mediaType != "text/event-stream"`.
2. **Optional `connectors.ResourcesChanged` capability (`ports.go`, `mcp/client.go`, `mcp/stream.go`, `manager/subscriptions.go`):**
   - Define single-method optional interface `connectors.ResourcesChanged` (`ResourcesChanged() <-chan struct{}`) mirroring `Session.Changed()`, keeping `connectors.Resources` within the five-method `interfacebloat` limit (`A-4`).
   - Register `ResourceListChangedHandler` in `mcp.session.options()` closing and replacing `s.resourcesChanged` (nil when the server does not advertise `resources.listChanged` on a transport that delivers list-changed notifications), and treat `params.Notifications.ResourcesListChanged` alongside `ToolsListChanged` in `s.acknowledging` for the shared list-changed `subscriptions/listen` stream.
   - In `Manager.watch`, track `seen` subscribed URIs for the current watch, capture `ResourcesChanged()` before each `session.Resources(ctx)` listing, and on `<-changed` subscribe to and emit only unseen URIs on the same session.
3. **UTC timestamp fallback in `a2a/stream.go` (`enqueueUpdate`):**
   - When `item.Timestamp == ""`, assign `time.Now().UTC().Format("2006-01-02T15:04:05.000Z")` before enqueuing `item`, preserving server-supplied timestamps whenever present.

## MODIFIED Requirements

### Requirement: Universal MCP resource subscriptions without polling

When an MCP server advertises `resources.subscribe`, `connectors` SHALL list, read, and subscribe to resources via `subscriptions/listen` (guarding nil listen/ack notification payloads without mutating caller slices) and hear `notifications/resources/list_changed`. On subscribe, reconnect, or update, the manager SHALL read the resource (draining bounded `"has_more": true` pages) and emit signals without polling, subscribing new URIs in place.

#### Scenario: Pipeline: Subscription delivers resource update on connect and notification
- **GIVEN** an MCP server advertising `resources.subscribe` and exposing a resource `board://projects/duq/feed`
- **WHEN** a session opens and subscribes, and later the server emits `notifications/resources/updated` for that URI
- **THEN** the connector reads the resource on subscribe and again on notification without polling, emitting each update once

#### Scenario: Pipeline: Reconnect reads missed resource state once
- **GIVEN** an open subscription whose MCP session ends and reconnects
- **WHEN** the connector manager re-establishes the session and re-subscribes
- **THEN** it reads the subscribed resource once after `subscriptions/listen` acknowledges, delivering updates that occurred while disconnected

#### Scenario: Pipeline: Resource list changes subscribe to newly added resources without closing the session
- **GIVEN** an open MCP session subscribed to an initial resource on a server advertising `resources.subscribe` and `resources.listChanged`
- **WHEN** the server adds a new resource and emits `notifications/resources/list_changed`, then emits `notifications/resources/updated` on the new URI
- **THEN** the connector manager re-lists resources, subscribes to and reads only the newly added URI, and delivers subsequent updates on the existing open session

#### Scenario: Pipeline: Paginated resource updates drain bounded has_more pages and guard malformed subscription frames
- **GIVEN** a subscribed resource returning multi-page JSON with `"has_more": true` (and a cursorless resource always returning `"has_more": true`), plus MCP `subscriptions/listen` and `notifications/subscriptions/acknowledged` frames with nil `Notifications` or spare-capacity `ResourceSubscriptions` slices
- **WHEN** the manager reads the resource and the MCP middleware processes those frames
- **THEN** `emitResource` drains all `"has_more": true` pages up to the 16-page bound without looping forever, and the MCP middleware handles nil frames without panicking and without mutating `ResourceSubscriptions` backing arrays

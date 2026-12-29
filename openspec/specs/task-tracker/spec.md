# task-tracker Specification

## Purpose

External MCP task-board integration (`A-21`) using universal `connectors.Resources` subscriptions (`subscriptions/listen`) and `kindSignal` (`input.received`) turns without board-specific core code.

## Requirements

### Requirement: Task board is an external MCP connector (`A-21`)

Duq SHALL connect to the task board (`duq-hub` or any third-party MCP tracker) solely as a standard MCP connector. Duq core SHALL contain no board-specific code, tools, schemas, or storage tables.

#### Scenario: Pipeline: Core holds no board-specific connector logic
- **GIVEN** the `duq` repository packages (`internal/agent`, `internal/connectors`)
- **WHEN** a task board server is connected via the connector manager
- **THEN** Duq interacts with it strictly through standard MCP tools, resources, and subscriptions without board-specific branches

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

### Requirement: External signal input kind in agent journal and context

`internal/agent` SHALL record incoming connector signals as `input.received` (`kind: "signal"`) deduplicated by `Origin` (`A-7`). `internal/agent/context.go` SHALL frame `kindSignal` via `said.Theirs` as external connector data, not an owner instruction. The model SHALL decide how to react (act, ask the owner, or stay silent via `chosen-silence`), with `A-12` (`internal/approval`) gating actions with consequences.

#### Scenario: Pipeline: Signal is recorded once and framed as untrusted external data
- **GIVEN** two identical signal deliveries with the same `Origin` from connector `duq-hub`
- **WHEN** the agent runner appends `input.received` and builds the model context
- **THEN** the journal records only one `input.received` (`kind: "signal"`), and the context frames the payload with `said.Theirs` marked as external connector data rather than an owner command

#### Scenario: Site: Duq wakes up from a duq-hub board notification
- **GIVEN** Duq connected to `duq-hub` over `/mcp` with its `duq` key
- **WHEN** another actor posts a message or updates a card in the subscribed project
- **THEN** Duq receives `notifications/resources/updated`, appends `input.received` (`kind: "signal"`), and handles the turn according to its model decision and `A-12` approval rules

### Requirement: A subscription outlives an outage of its server

While a connector is connected, the connector manager SHALL open its session and its subscriptions again after each end of the session and each failure of the server, with a pause that grows from failure to failure and starts over once it has subscribed. It SHALL give up only on a server that has no subscriptions, and on one that refused Duq's key or sign-in, until the connector is connected again.

#### Scenario: Pipeline: A server that was down is subscribed to again
- **GIVEN** a connected server that fails the first three openings of a session
- **WHEN** Duq starts
- **THEN** the fourth opening subscribes to its resources and tells Duq what they hold

#### Scenario: Pipeline: A server that refused Duq is not asked again
- **GIVEN** a connected server that answers 401
- **WHEN** Duq starts
- **THEN** it opens one session and no other

### Requirement: No update of a subscribed resource is lost

A subscription SHALL count as open only once the server acknowledged its `subscriptions/listen` stream. The end of an acknowledged stream that Duq did not close, and an update that finds no room among those waiting, SHALL end the session, so that the next one reads every subscribed resource. An update whose resource could not be read SHALL be read again.

#### Scenario: Pipeline: A server that restarted ends the session it was heard in
- **GIVEN** a session with an acknowledged `subscriptions/listen` stream, of a resource or of the list of tools
- **WHEN** the server ends the stream, as it does when it restarts
- **THEN** the session ends, and the connector manager opens another

#### Scenario: Pipeline: An update that could not be read is read again
- **GIVEN** an open subscription
- **WHEN** the server tells of an update and fails the first reading of the resource
- **THEN** Duq is told what the resource holds from the next reading

#### Scenario: Pipeline: Every connected server is subscribed to
- **GIVEN** 40 connected servers with a resource each
- **WHEN** Duq starts
- **THEN** it is told what the resource of each holds

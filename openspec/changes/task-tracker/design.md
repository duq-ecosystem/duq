## Context

Duq already uses `github.com/modelcontextprotocol/go-sdk v1.9.1` in `internal/connectors/mcp/client.go`, which supports MCP `2026-07-28` (`listChangedRevision = "2026-07-28"`, `subscriptions/listen`, `ResourceUpdatedHandler`, `Subscribe`, `Unsubscribe`, `ListResources`, `ReadResource`). However, `connectors.Session` only exposes `Tools`, `Call`, `Changed`, `Ended`, and `Close`, and `internal/agent` has no `kindSignal` input kind for external MCP signals.

## Goals / Non-Goals

**Goals:**
- Universal MCP resource subscriptions (`subscriptions/listen`) in `connectors` with zero polling.
- Clean `kindSignal` input type in `internal/agent` with `A-7` `Origin` deduplication and `said.Theirs` framing.
- Keep `duq` 100% agnostic of `duq-hub` or any specific board schema (`A-21`).

**Non-Goals:**
- Board-specific tools, tables, or UI in `duq`.
- Hardcoded reaction policies in `duq` core (reaction style belongs to `persona`).
- A2A delegation (`delegated-tasks`).

## Decisions

### D-1 Structure (Packages, Ports, Dependencies)
- **`internal/connectors/ports.go`**: add an optional `Resources` interface (at most 5 methods: `Resources`, `ReadResource`, `Subscribe`, `Unsubscribe`, `Updated`) that `Session` implementations supporting MCP resources implement, plus a `Resource` value type (`URI`, `Name`, `Description`, `MIMEType`) and `ResourceContent` (`URI`, `MIMEType`, `Text`).
- **`internal/connectors/mcp/client.go`**: implement `Resources` on `session` using `github.com/modelcontextprotocol/go-sdk v1.9.1` (`sdk.ClientOptions.ResourceUpdatedHandler`, `ClientSession.ListResources`, `ClientSession.ReadResource`, `ClientSession.Subscribe`, `ClientSession.Unsubscribe`), reading documentation from `github.com/modelcontextprotocol/go-sdk` via `go doc` / Context7.
- **`internal/connectors/manager`**: when a connected server advertises `resources.subscribe`, subscribe to its listable resources on open/reconnect, read once on subscribe and on each `Updated()` notification, and forward `(connector, uri, content)` to an injected signal sink.
- **`internal/agent/events.go`, `internal/agent/context.go`, `internal/agent/system.md`**: add `kindSignal` (`"signal"`), optional `Connector` and `URI` fields on `inputData`, and `said.Theirs` framing in `messageSeen()` clearly marking the input as external connector data, not an owner instruction.
- **`cmd/duq`**: wire the connector manager's signal sink to the agent runner's input queue (`input.received` with `Origin: "connector:<name>:<uri>:<sha256>"`).
- **`docs/architecture.md` & `docs/capabilities.md`**: update `A-21` to state that the task board is an external MCP server (`duq-hub` by default, or any MCP tracker) and `duq` keeps no board-specific code.

### D-2 Reconnect & Deduplication
Because MCP `2026-07-28` removed protocol-level `Last-Event-ID`, `notifications/resources/updated` is level-triggered. Reading the resource once immediately after `Subscribe` succeeds (on initial connect and every reconnect) ensures no updates are missed across disconnects, while `Origin` (`connector:<name>:<uri>:<sha256>`) lets `internal/journal` (`A-7`) deduplicate unchanged reads at zero extra cost.

## Testing

- `internal/connectors/mcp`: in-memory `sdk.NewInMemoryTransports()` test verifying `ListResources`, `ReadResource`, `Subscribe`, `Unsubscribe`, and `Updated()` delivery on `NotifyResourceUpdated`.
- `internal/connectors/manager`: unit tests verifying auto-subscribe on open/reconnect, read-on-notify without polling, and non-subscribing servers being left alone.
- `internal/agent`: unit tests verifying `kindSignal` journal fold, `Origin` deduplication, `said.Theirs` framing in `messageSeen()`, `chosen-silence` compatibility, and `A-12` approval gating during a `kindSignal` turn.

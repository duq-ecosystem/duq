## Why

Duq needs to work with an external task board (`duq-hub` or any standard MCP tracker) and wake up from MCP resource change notifications without polling and without hardcoding board-specific concepts into Duq's core. Today, `docs/architecture.md` rule `A-21` states that Duq keeps no board of its own and treats it as a third-party tracker reached by MCP, while `internal/connectors/mcp` only listens to `tools/list_changed` and has no universal MCP resource subscription or `kindSignal` input type in `internal/agent`.

## What Changes

- **Architecture rule `A-21` (`docs/architecture.md`)**: clarified so the task board is an external MCP server (such as the project's `duq-hub` or any MCP tracker) connected as a standard connector; Duq core contains zero board-specific code, tools, or tables.
- **Universal MCP Resource & Subscription support (`internal/connectors`, `internal/connectors/mcp`, `internal/connectors/manager`)**:
  - Extend `connectors` port with a focused `Resources` interface (`Resources`, `ReadResource`, `Subscribe`, `Unsubscribe`, `Updated`) so any MCP server advertising `resources.subscribe` is subscribed to over MCP `2026-07-28` `subscriptions/listen`.
  - On initial connect/reconnect and on `notifications/resources/updated`, read the updated resource once and emit a connector signal to the agent runner (no polling).
- **Signal input type (`internal/agent`)**:
  - Add `kindSignal` (`kind = "signal"`) for `input.received` events originating from external MCP connectors, deduplicated by `Origin` (`A-7`).
  - Frame signal payloads in `internal/agent/context.go` via `said.Theirs` so the model clearly distinguishes external connector data from an owner instruction.
  - The model decides how to react (act, ask the owner, or stay silent via `chosen-silence`), while `A-12` (`internal/approval`) continues to gate any tool call with consequences.

## Capabilities

### New Capabilities

- `task-tracker`: universal MCP resource subscriptions (`subscriptions/listen`) in `connectors` and `kindSignal` external signal handling in `agent`, enabling Duq to work with `duq-hub` or any MCP task board without board-specific core code.

## What is stored

No new Postgres tables or columns. Incoming MCP resource update signals are appended to the existing `events` journal as `input.received` with `kind: "signal"` and `Origin: "connector:<connector>:<uri>:<hash_or_seq>"` for `A-7` deduplication.

## What is deliberately absent

- Any board-specific code, tables, tools, or `duq-hub` URL/schema assumptions in `duq`.
- Polling loops or timers for checking MCP resources.
- Hardcoded board-reaction policies in `duq` core (how Duq chooses to act vs ask the owner belongs to `persona`).
- A2A delegation (`delegated-tasks` is a separate capability).

## Impact

- `internal/connectors/ports.go`, `internal/connectors/mcp/client.go`, `internal/connectors/manager/`: resource listing, reading, and `subscriptions/listen` lifecycle.
- `internal/agent/events.go`, `internal/agent/context.go`, `internal/agent/system.md`, `internal/agent/runner.go` (or input wiring in `cmd/duq`): `kindSignal` event handling and `said.Theirs` framing.
- `docs/architecture.md` (`A-21`) and `docs/capabilities.md` (`task-tracker`).

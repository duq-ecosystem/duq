## Why

Duq answers when spoken to or when an subscribed MCP resource updates (`kind: "signal"`), yet the owner cannot tell Duq `"do this at a time"` (a one-shot reminder, a recurring interval check, or a calendar-aligned cron job in a named timezone) or `"do this when that happens"` (reacting with a custom owner prompt when a connector emits a matching resource update, optionally coalescing an event burst into one turn). Adding persistent time and event triggers lets Duq act autonomously on schedules and external connector signals through the single append-only journal (`A-6`, `A-7`) without polling (`A-18`).

## What Changes

- Add migration `internal/migrations/0020_triggers.sql` creating table `triggers` (`id`, `name`, `prompt`, `kind`, `schedule`, `timezone`, `connector`, `uri`, `match_text`, `window_seconds`, `once`, `enabled`, `next_run_at`, `last_run_at`, `created_at`) and partial index `triggers_due_idx` on `(next_run_at) WHERE enabled AND next_run_at IS NOT NULL`.
- Add port `internal/triggers` (`Store` with 5 methods: `Create`, `List`, `Update`, `Delete`, `ClaimDue`; `Trigger` validation, cadence-preserving `Advance`, event matching `MatchesEvent`, and stdlib 5-field POSIX cron evaluator `NextCron` backed by embedded `time/tzdata` so IANA timezones work inside `bookworm-slim`).
- Add in-memory double and contract suite `internal/triggers/triggerstest` and Postgres adapter `internal/triggers/postgres` (`SELECT ... FOR UPDATE` / `FOR UPDATE SKIP LOCKED` transactions).
- Add machine-free application package `internal/triggers/runner`:
  - Event-driven loop `Run(ctx)` waiting exclusively on `context.WithDeadline(ctx, *earliest)` and an internal nudge channel (`A-18`: zero polling, zero `time.Sleep`/`time.Ticker`/`time.Timer`).
  - Signal router `OnSignal(ctx, connector, uri, content)` matching enabled `event` triggers, supporting `once` atomic auto-disable and `window_seconds` in-memory storm coalescing (deduplicating identical events and capping stored payloads at 32 items per window), and forwarding unmatched signals to `FallbackSignal` (`Agent.Signal`).
  - Four core tools (`trigger_create`, `trigger_list`, `trigger_update`, `trigger_delete` with `Consequences: false`, validated via `internal/toolschema`) so the model manages the owner's triggers directly; any downstream tool with consequences invoked when a trigger turn runs still passes the owner approval gate (`A-12`).
- Add `kindTrigger` (`"trigger"`) to `internal/agent` (`Agent.Trigger`, `inputData` fields `trigger_id`, `trigger_name`, `payload`, pre-conversation `owner language` mark, and `said.Theirs` framing of untrusted external event payloads), wire `internal/triggers/runner` and `_ "time/tzdata"` in `cmd/duq`, and enforce strict `depguard` rules in `.golangci.yaml`.
- Stored state: table `triggers` in Postgres (`0020_triggers.sql`), required so scheduled and event-driven instructions survive restarts (`A-6`) and due rows are claimed atomically without duplicate turns. Zero secrets and zero `.env.example` variables are added.
- Deliberately absent: no polling loop (`A-18`), no external cron daemon or message broker, no arbitrary shell/script execution outside model turns and `internal/approval` (`A-12`), and no new inbound webhook listener (external signals enter through connected MCP servers per `A-17`).

## Capabilities

### New Capabilities
- `triggers`: Persistent one-shot (`at`), recurring (`every`, `cron` with IANA `timezone`), and connector-signal (`event` with optional `uri`, `match`, `once`, and `window_seconds` storm coalescing) triggers managed by core tools and executed as `kind: "trigger"` journal turns without polling.

### Modified Capabilities
- `input-types`: `input.received` (`internal/agent/events.go`) adds `trigger` (for a fired time or event trigger) and `signal` (for an unmatched connector resource update) alongside `message`, `version`, `approval`, `notice`, `command`, and `talk`.

## Impact

- `internal/migrations/0020_triggers.sql`
- `internal/triggers/`, `internal/triggers/triggerstest/`, `internal/triggers/postgres/`, `internal/triggers/runner/`
- `internal/agent/events.go`, `internal/agent/context.go`, `internal/agent/turns.go`, `internal/agent/trigger.go`
- `cmd/duq/main.go`, `cmd/duq/outside.go`, `cmd/duq/core.go`
- `.golangci.yaml`, `test/integration/triggers_test.go`, `test/integration/migrations_test.go`

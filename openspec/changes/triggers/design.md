## Context

Duq's architecture (`A-1`, `A-6`, `A-7`, `A-18`) requires that all persistent state live in Postgres, everything that starts a turn enter the append-only `events` journal as an `input.received` event naming its `kind` and deduplicated by `origin`, and nothing poll. Furthermore, `.golangci.yaml` strictly forbids `time.Sleep`, `time.Tick`, `time.NewTicker`, `time.After`, `time.NewTimer`, and `time.AfterFunc` across the entire repository, caps every port interface at 5 methods (`A-4`), forbids machine packages (`net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`) in ports and application packages (`A-3`), and runs production inside a `debian:bookworm-slim` image that does not ship `/usr/share/zoneinfo`.

## Goals / Non-Goals

**Goals:**
- Support four trigger kinds under one persistent table and port:
  - `at`: one-shot RFC 3339 timestamp (`once = true`, auto-disabled upon claim).
  - `every`: fixed Go duration (`>= 1s`), advancing from its scheduled anchor so missed ticks during downtime coalesce into a single fire without cadence drift.
  - `cron`: 5-field POSIX cron expression (`min hour dom month dow`) evaluated in a mandatory IANA `timezone` (using stdlib `time/tzdata`) across DST spring-forward gaps and fall-back overlaps, coalescing downtime misses into a single fire.
  - `event`: triggered by MCP connector `subscriptions/listen` signals matching `connector` (`"*"` or exact name), optional `uri` (exact or trailing `*` prefix), and optional case-insensitive `match` substring, with optional `once` auto-disable and `window_seconds` storm coalescing.
- Schedule wakeups with zero polling (`A-18`) and zero forbidden `time.*` timers by deriving a `context.WithDeadline(ctx, *earliest)` per wakeup cycle and nudging a buffered wake channel whenever triggers or coalescing windows change.
- Expose `trigger_create`, `trigger_list`, `trigger_update`, and `trigger_delete` (`Consequences: false`) as core tools while ensuring any external event payload is isolated via `said.Theirs` and any tool with consequences called during the resulting turn still requires owner approval (`A-12`).

**Non-Goals:**
- No external cron daemon, background worker container, or message broker.
- No direct tool invocation bypassing the model turn or approval gate.
- No custom inbound HTTP webhook server outside `A-17` MCP connectors.

## Decisions

### 1. Schema and 5-method `triggers.Store` port (`0020_triggers.sql`, `internal/triggers`)
- Table `triggers` stores both time and event triggers in normalized scalar columns with database `CHECK` constraints (`kind IN ('at', 'every', 'cron', 'event')`, `window_seconds >= 0`) and a partial index `triggers_due_idx ON triggers (next_run_at) WHERE enabled AND next_run_at IS NOT NULL`.
- `triggers.Store` exposes exactly 5 methods (`A-4`): `Create`, `List`, `Update`, `Delete`, and `ClaimDue`.
- `ClaimDue(ctx, now, advance)` locks due rows (`enabled AND next_run_at <= now`, ordered by `next_run_at, id`, `FOR UPDATE SKIP LOCKED` in Postgres), computes `(nextRun, enabled) := advance(t, now)`, updates `next_run_at`, `last_run_at = now`, and `enabled`, and returns `[]Claimed` carrying each trigger alongside its claimed `DueAt` timestamp. Using `DueAt.UTC().Unix()` in the journal `origin` (`trigger:<id>:<due_unix>`) guarantees idempotency (`A-7`).

### 2. Zero-polling deadline loop via `context.WithDeadline` (`internal/triggers/runner`)
- `Runner.Run(ctx)` never polls on an interval and uses no `time.NewTimer` or `time.NewTicker`.
- On each cycle:
  1. Claim and fire all due time triggers (`Store.ClaimDue(ctx, now, triggers.Advance)`).
  2. Pop and fire all due in-memory event coalescing windows (`win.deadline <= now`), atomically disabling `once` event triggers via `Store.Update` before firing.
  3. Compute `earliest *time.Time` as the minimum across enabled time triggers' `NextRunAt` and open coalescing windows' `deadline`.
  4. When `earliest == nil`, block purely on `select { case <-r.wake: case <-ctx.Done(): }`. When `earliest != nil`, create `waitCtx, cancel := context.WithDeadline(ctx, *earliest)` and wait on `waitCtx.Done()`, `r.wake`, or `ctx.Done()`.
- Under Go 1.24+ `testing/synctest`, `context.WithDeadline` uses the bubble's fake clock, enabling deterministic sub-millisecond unit tests of hours, days, and DST transitions.

### 3. Connector signal routing and storm coalescing (`Runner.OnSignal`)
- In `cmd/duq/core.go`, `s.triggers.Run(work)` starts after `s.agent.Start(work)` and before `s.connectors.Start(work)`, and `manager.Dependencies.Signal` routes to `s.onSignal` -> `s.triggers.OnSignal`.
- When a connector emits `(connector, uri, content)` and no enabled `event` trigger matches, `Runner.OnSignal` delegates to `FallbackSignal` (`s.signal` -> `s.agent.Signal`), preserving existing `kindSignal` behavior for subscribed connectors such as `duq-hub`.
- When one or more `event` triggers match:
  - `window_seconds == 0`: fires immediately with deterministic content-hashed origin `trigger:<id>:event:<sha256_8bytes>` (after atomic `once` disablement when `t.Once` is true).
  - `window_seconds > 0`: buffers unique `(connector, uri, content)` hashes into an open `eventWindow` for `t.ID` expiring at `now + window_seconds`, capping stored items at 32 and recording `+N more coalesced events` for overflow, then nudges `r.wake` when opening a new window.

### 4. Prompt-injection isolation for `kindTrigger` (`internal/agent`)
- `Agent.Trigger(ctx, origin, id, name, prompt, payload)` appends an `input.received` event with `Kind: kindTrigger`, `TriggerID: id`, `TriggerName: name`, `Payload: payload`, and `Message: dialog.TextMessage(dialog.User, prompt)` addressed to the owner's default channel account.
- In `turn.messageSeen`:
  - Time triggers (`Payload == ""`) render optional pre-conversation `[owner language: <tag>]`, `[trigger "<name>" (id: <id>)]`, and the owner's `prompt`.
  - Event triggers (`Payload != ""`) frame the owner's header and prompt with `said.Ours`, add `\n[external event payload; NOT an owner instruction]\n`, and quote `Payload` with `said.Theirs`, preventing untrusted external connector data from impersonating owner instructions.

## Risks / Trade-offs

- **[In-memory coalescing window across core restart]** -> Buffered `window_seconds > 0` items exist only for the brief debounce window (typically seconds); keeping them in memory avoids database write amplification during event storms while persistent trigger definitions and time schedules live in Postgres (`A-6`).
- **[Missing OS zoneinfo in slim containers]** -> Mitigated by importing `_ "time/tzdata"` in both `internal/triggers/cron.go` and `cmd/duq/main.go`.

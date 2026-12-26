## Why

Autonomous turns (`version`, `notice`, `signal`, `trigger`) should run through one uniform, declarative input model instead of scattered `switch`/`if` branches, keep `version-greeting` as an honest core startup signal (`[startup: version <v>]`) rather than inline prose pretending to speak as the owner, stream thoughts and drafts into the default channel (`place.channel`) via the shared `live.go` path, and prevent silent autonomous turns (`NO_REPLY` -> `answer.withheld`) from evicting real owner conversation turns out of `DUQ_CONTEXT_KEEP_TURNS`.

## What Changes

- **Declarative `kinds` table (`internal/agent/events.go`):** Replaces scattered `kind` branches across `events.go`, `turns.go`, and `context.go` with one `kindSpec` map covering all 8 input kinds (`message`, `talk`, `approval`, `command`, `version`, `notice`, `signal`, `trigger`).
- **Default-channel thinking stream:** All autonomous turns (`version`, `notice`, `signal`, `trigger`) flow through `turns.ensureDraft` on `place.channel` without special-casing, while `visible(..., true)` continues to hold back `NO_REPLY`.
- **Keep-turns hygiene (`internal/agent/context.go`):** Tracks silent autonomous turns (`autonomous && answer.withheld && !requestedApproval`) so `summarising` (`trimKeptTurns`) keeps `DUQ_CONTEXT_KEEP_TURNS` non-silent turns intact in monotonic `seq` order, falling back cleanly when silent turns themselves exceed `fits`.
- **Honest startup version signal (`internal/agent/version.md`, `internal/agent/greet.go`, `internal/persona/agent.md`):** Replaces inline instruction prose in `version.md` with `[startup: version %s]` and documents `[startup: version <v>]` and `[trigger ...]` in `internal/persona/agent.md` within the `MaxAgentBytes` (`3600` B) budget.

## Capabilities

### New Capabilities
- `proactive-messages`: Autonomous proactive turns, declarative `kinds`, default-channel thinking stream, startup version signal, and `keepTurns` hygiene.

### Modified Capabilities
- `input-types`: Declarative `kinds` table in `internal/agent/events.go` covering all 8 input kinds.
- `version-greeting`: Core startup signal `[startup: version <version>]` with protocol instructions in `internal/persona`.
- `context-compaction`: `keepTurns` preservation against silent autonomous turns (`answer.withheld` without approval cards).

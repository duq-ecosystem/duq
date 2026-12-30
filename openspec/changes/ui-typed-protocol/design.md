# Design: Typed UI-Executor Protocol and Native Wayland Hardening

## Context

`ui_task` (`internal/ui/tools/task.go`) executes multi-step browser and desktop UI workflows on `CheapEngine` (`A-11`, `A-22`) while keeping intermediate `@e1..@eN` trees and Set-of-Marks JPEG frames out of the main conversation. Although functionally complete, its first iteration inspected formatted `tools.Result.Content` strings, free-form text prefixes (`DONE:` / `NEXT:` / `NEEDS_OWNER:` / `INTERRUPTED:`), and HTTP error substrings. Separately, `cua v0.1.4` resolved four Linux Wayland / `AT-SPI2` edge cases (`ScreenCast.SelectSources`, stale portal session recovery, `XDG_RUNTIME_DIR` socket auto-discovery, and `:1.x` D-Bus bus name window IDs).

## Goals / Non-Goals

**Goals:**
- Remove 100% of string scraping from `ui_task`:
  1. Direct typed `ui.Snapshot` and `ui.ActResult` capture inside `internal/ui/tools`.
  2. Schema-validated `ui_finish(status, summary)` tool inside `ui_task`'s scoped `tools.Provider`.
  3. Typed `errors.Is(err, engine.ErrMediaUnsupported)` detection for vision-to-text fallback.
- Upgrade `github.com/duq-ecosystem/cua` to `v0.1.4` so Linux X11, Linux Wayland, and Windows share verified `desktop.Driver` semantics.
- Preserve every existing `engine-native` and `engine-isolation` invariant (`internal/engine` exports only port types and named sentinel errors; `native` error strings remain `"the model provider answered <status>: <message>"`).

**Non-Goals:**
- Changing `proto/duq/engine/v2/engine.proto` (in Duq's architecture, `native` has `Runtime: false` and always runs in-process inside `duq` core, never behind `duq engine` / `remote.Server`).
- Changing the external `ui_task` input schema or external `tools.Tool` names offered to the primary agent.

## Decisions

### 1. Typed `engine.ErrMediaUnsupported` in `internal/engine` and `internal/engine/native`
- `internal/engine/engine.go` defines `ErrMediaUnsupported = errors.New("the model provider rejected image or media input.")` alongside the existing named sentinel errors.
- `internal/engine/native/wire.go` returns an unexported `statusError{code, message}` from `do(...)` whose `Error()` formats the exact required sentence `"the model provider answered %d: %s"`.
- In `internal/engine/native/native.go`, when `req.hasMedia()` is `true` and `do(...)` returns a `statusError` with HTTP `400`, `415`, or `422`, `complete(...)` wraps it in `mediaUnsupportedError{err: se}` (`Error()` delegates to `se.Error()`, `Unwrap()` returns `se`, and `Is(target)` matches `target == engine.ErrMediaUnsupported`).
- Consequence: text-only HTTP `400` errors never trigger false vision fallbacks, media HTTP `400`/`415`/`422` errors match `errors.Is(err, engine.ErrMediaUnsupported)` without substring checks, and all owner-facing error messages remain identical.

### 2. Package-Private Context Observation of `ui.Snapshot` and `ui.ActResult`
- Because `browser_*`, `screen_*`, and `ui_task` live in the same package (`internal/ui/tools`), `tools.go` defines an unexported `uiObservation` struct and `withObservation(ctx, &obs)` helper using a private `observationKey` context key.
- `browserSnapshotTool` and `screenSnapshotTool` call `observeSnapshot(ctx, snap)` with the typed `ui.Snapshot`; `browserActTool` and `screenActTool` call `observeAct(ctx, res)` with the typed `ui.ActResult`.
- `taskRunner.Call` passes a stack-local `uiObservation` per inner tool invocation while holding `r.mu` (serializing concurrent tool calls on the target UI). `recordStep` reads `obs.interrupted`, `obs.interruptReason`, `obs.snapshot.ID`, `obs.snapshot.Title`, `obs.snapshot.URL`, and `obs.snapshot.Text()` directly from Go struct fields.

### 3. Schema-Validated `ui_finish` Control Tool
- `taskRunner` adds `ui_finish` (`InputSchema` generated via `toolschema.For[uiFinishArgs]()`, `Bounded: true`) to its scoped tool list alongside the 3 domain UI tools.
- `ui_finish` accepts `status` (`"completed"`, `"needs_owner"`, or `"interrupted"`) and non-empty `summary`. It does not consume `stepsUsed` or `chunkToolBudget`, so the model can always terminate cleanly even right after reaching the step or chunk budget.
- Chunk continuation and termination are decided purely from typed runner fields:
  1. `r.interrupted` -> `status=interrupted` (using `r.finishSummary` if provided via `ui_finish`, else `r.interruptReason`).
  2. `r.finishStatus != ""` -> `status=r.finishStatus`, `summary=r.finishSummary`.
  3. `r.budgetExhausted || (r.stepsUsed >= r.maxSteps && r.chunkYielded)` -> `status=max_steps_reached`.
  4. `!r.chunkYielded` (model ended the turn naturally without hitting the chunk checkpoint) -> `status=completed`.
  5. `r.chunkYielded` -> advance to next chunk (with empty-chunk spin protection).

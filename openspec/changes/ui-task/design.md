# Design: ui-task

## Context

`cmd/duq` already opens three concurrent model levels (`models.Default`, `models.Cheap`, `models.Strong`) behind `engine.Engine` (`A-11`, `A-22`), wrapped with OpenTelemetry and token-watchdog instrumentation. `internal/ui/tools` exposes the six atomic UI tools (`browser_tabs`, `browser_snapshot`, `browser_act`, `screen_windows`, `screen_snapshot`, `screen_act`), while `internal/engine/remote` serializes per-level `Step` calls via a single-slot channel (`slotState.running`).

## Goals / Non-Goals

- **Goals:**
  - Keep atomic `browser_*` and `screen_*` tools available to `default` for fast 1–2-step operations while providing `ui_task` for multi-step navigation, form workflows, and desktop GUI tasks.
  - Reuse `BrowserTools(cfg)` and `ScreenTools(cfg)` directly with zero code duplication and zero `github.com/duq-ecosystem/cua` imports outside `pkg/node/local` and `internal/nest/host`.
  - Bound sub-executor context growth via chunked `CheapEngine.Step` calls (at most 3 UI tool calls per chunk) carrying only a compact step log and the latest 2 snapshots, releasing `models.Cheap` between chunks so concurrent live voice (`voicebrain`) remains responsive.
  - Handle text-only `native` providers gracefully by falling back from `vision=true` to `vision=false` on HTTP `400` / unsupported-image errors without losing completed steps.
  - Preserve human-in-the-loop safety: halt immediately when `screen_act` or `browser_act` reports `interrupted=true` (owner moved physical mouse or clicked Stop on Duck HUD) and stop with `status=needs_owner` on CAPTCHA, 2FA, credentials, or payment/irreversible confirmations.
- **Non-Goals:**
  - Coupling `internal/ui/tools` to `internal/voice/brain` or specific engine adapters (`claude`, `antigravity`, `native`).
  - Bypassing CAPTCHAs, authentication gates, or payment confirmations.

## Decisions

1. **Scoped `tools.Provider` over existing `BrowserTools` / `ScreenTools`:**
   - `UITaskTool` validates `domain` (`"browser"` or `"screen"`), `goal`, `max_steps` (`1..25`, default `12`), and `target` up front via `resolveTarget`.
   - It constructs the domain's existing 3 `tools.Tool` handlers and wraps them in a task-scoped `tools.Provider` that pins `"target"` in every tool invocation's JSON arguments (preventing inner model calls that omit `target` from accidentally hitting `"nest"` when a paired node was requested) and strips `"vision"`/`"marks"` whenever vision is disabled.
2. **Chunked `CheapEngine.Step` with sliding 2-snapshot window:**
   - Both CLI adapters (`claude`, `antigravity` via `mcpbridge`) and `native` run an internal tool loop within a single `Engine.Step`. Running 12+ UI steps inside one unbroken `Step` would retain every intermediate tree/JPEG in that step's context and hold `models.Cheap` continuously for tens of seconds.
   - Instead, the scoped `tools.Provider` allows up to `chunkToolBudget = 3` real UI tool calls per `Step`. On a 4th call within the same `Step`, it executes no action and returns a lightweight checkpoint prompt instructing the model to reply `NEXT: <next action>` (or `DONE:` / `NEEDS_OWNER:`).
   - Short 1–3-call tasks finish in a single `CheapEngine.Step` with zero extra round trips. Longer tasks start the next `Step` with a fresh `Session: ""` containing only `goal`, the compact 1-line history of executed calls, and at most the 2 most recent `@e1..@eN` snapshots (with JPEG `dialog.Blob` kept only on the latest snapshot, trimmed further if `CheapFits` requires).
3. **Resilient vision fallback and structured terminal statuses:**
   - When `vision` is enabled (default `true`) and a chunk that sent image blobs fails with an HTTP `400` / unsupported-image provider error, `ui_task` disables vision, strips cached blobs, and retries from the current step state in text-only `@e1..@eN` mode.
   - Terminal outcomes format a compact (<1 KB) plain-text report for `default`: `status` (`completed`, `interrupted`, `needs_owner`, or `max_steps_reached`), `domain`, `target`, `steps_used`, `vision`, last observed `url` / `title` / `snapshot_id`, and the concise summary.

## Budget

- `internal/ui/tools`: +280 lines working code (`task.go` + `Config` fields), +260 lines unit tests (`task_test.go`).
- `cmd/duq`: +6 lines wiring `CheapEngine` and `CheapFits`.

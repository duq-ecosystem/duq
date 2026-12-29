# Proposal: ui-task

## Why

Atomic browser and desktop tools (`browser_tabs`, `browser_snapshot`, `browser_act`, `screen_windows`, `screen_snapshot`, `screen_act`) work well for 1–2-step lookups, but during 10–15-step exploratory flows across unfamiliar SPAs or desktop windows, running every observation-action cycle through the primary `default` engine accumulates intermediate `@e1..@eN` trees in the main turn, increases per-click latency, and spends frontier-model tokens on routine navigation. Delegating multi-step UI execution to `engines[models.Cheap]` inside a bounded, sliding-window tool keeps the main conversation context and prompt cache clean while letting live voice (`voicebrain`) interleave smoothly between chunks.

## What Changes

- Add built-in `ui_task` (`Consequences: false`) to `internal/ui/tools`, delegating multi-step `"browser"` or `"screen"` goals on `"nest"` or any paired `duq-node` to `engines[models.Cheap]` (`engine.Engine`, `A-11`, `A-22`) directly over the existing `BrowserTools` and `ScreenTools` implementations without duplicating transport or driver logic.
- Execute `CheapEngine.Step` in short bounded chunks (up to 3 UI tool calls per chunk, up to `max_steps` default `12`, max `25`) with a sliding context window (compact chronological step log plus at most the 2 latest `@e1..@eN` snapshots and latest vision frame), discarding old trees and screenshots and releasing the `models.Cheap` slot between chunks so live voice calls never starve.
- Enforce the resolved `target` across all inner tool calls, automatically fall back to text-only accessibility snapshots (`vision=false`) if a text-only `native` model provider rejects image content (`400`), halt immediately on human takeover (`interrupted=true` from physical mouse movement or Duck HUD `stop_act`), and escalate via `status=needs_owner` on login credentials, 2FA, CAPTCHA, or payment/irreversible actions.
- Wire `CheapEngine` and `CheapFits` into `uitools.Config` in `cmd/duq`, update `.golangci.yaml` (`ui-tools` `depguard` allowlist for pure `internal/dialog` and `internal/engine` packages) and `AGENTS.md`.

## Capabilities

### New Capabilities

_(none)_

### Modified Capabilities

- `browser`: Add delegated multi-step `ui_task` (`domain="browser"`) execution over `engines[models.Cheap]` with sliding-window context compaction, target pinning, vision-to-text fallback, and owner escalation.
- `device-actions`: Add delegated multi-step `ui_task` (`domain="screen"`) execution over `engines[models.Cheap]` honoring Duck HUD shared control and immediate human mouse/HUD takeover (`status=interrupted`).

## Impact

- `internal/ui/tools`: `Config` (`CheapEngine`, `CheapFits`), `UITaskTool` (`task.go`), and unit tests (`task_test.go`).
- `cmd/duq`: Pass `cheapEng` and `cfg.fits[models.Cheap]` into `appendUITools`.
- `.golangci.yaml` & `AGENTS.md`: Permit `internal/dialog` and `internal/engine` in `ui-tools` (keeping `deny: *machine` and `only-cua` intact).

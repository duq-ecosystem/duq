## REMOVED Requirements

### Requirement: Delegated multi-step desktop screen executor with human-takeover propagation
**Reason**: Replaced multi-chunk `ui_task` and `ui_finish` round-trips with pre-seeded single-step native MCP desktop + `host_exec` execution.
**Migration**: Use `ui_task(domain="screen"|"all")` with uniform `screen_*`, `browser_*`, and target-pinned `host_exec` tools in one native `CheapEngine.Step`.

## ADDED Requirements

### Requirement: Pre-seeded native MCP desktop and cross-domain UI executor
`ui_task` (`Consequences: false`) SHALL support `domain="screen"` and `domain="all"` (`browser_*`, `screen_*`, and target-pinned `host_exec` when `NestExec`/`NodesExec` is wired) in one native `CheapEngine.Step`, pre-seeding `ScreenWindows` and focused `ScreenSnapshot`, polling and snapping newly opened windows on `host_exec(background=true)`, tolerating detached `exec.ErrWaitDelay` in `LocalActions.ExecCommand`, and halting as `status=interrupted` on `ui.ActResult.Interrupted`.

#### Scenario: Pipeline: Pre-seeded ui_task halts desktop execution immediately on human takeover or owner gate
- **GIVEN** `UITaskTool` wired with an in-memory `nodes.Screen` and a scripted `CheapEngine`
- **WHEN** `screen_act` inside `ui_task(domain="screen")` returns a typed `ui.ActResult{Interrupted: true, InterruptReason: "owner moved mouse"}`, and when `CheapEngine` encounters a 2FA gate and reports `[NEEDS_OWNER]`
- **THEN** `ui_task` halts further UI actions immediately and returns `IsError: false` with `status=interrupted` (carrying the typed `InterruptReason`) or `status=needs_owner` respectively

#### Scenario: Pipeline: ui_task domain all pre-seeds desktop state, launches apps via host_exec with auto-snapshot, and completes in one step
- **GIVEN** `UITaskTool` wired with `nodes.Browser`, `nodes.Screen`, and `nodes.DeviceActions` for a paired node and a scripted `CheapEngine`
- **WHEN** `ui_task(domain="all")` runs a cross-domain workflow reading pre-seeded window/tab state, launching a GUI app via `host_exec(background=true)`, acting on its auto-captured `@e1..@eN` snapshot, opening a temporary browser tab, and returning a final summary
- **THEN** all calls execute within one native `CheapEngine.Step` over a uniform tool list, `host_exec(background=true)` returns the newly opened window's `@e1..@eN` snapshot in one call, every call is pinned to the target node, and temporary browser tabs opened during the task are closed automatically on completion

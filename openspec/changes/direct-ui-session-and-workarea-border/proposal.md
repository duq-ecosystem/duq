## Why

Live owner desktop testing from `Duq HUD` (`events.seq=9145..9149`) exposed four concrete UX and latency defects:
1. Main text turns (`models.Default`) wrapped `ui_task` with four redundant `node_exec` shell calls and a 5-step procedural script (`49.1s` total vs `6.2s` inside `ui_task`) because tool/persona contracts did not state that `ui_task` launches and auto-closes GUI apps itself in one call.
2. `ScreenWindows` and `BrowserTabs(list)` did not start the `HudServer` UI session at `t=0ms` of `ui_task`, and `Screen` lacked an explicit `end_session` signal, leaving the screen border off during setup and stuck on for `12.9s` after Calculator had already closed.
3. On Linux GNOME/Ubuntu, the `4px` border was drawn at `(0,0)` underneath the compositor top bar and left dock, and expanded `Duq HUD` called `gtk_window_present` / `grab_focus` during `acting` transitions, stealing X11 focus.
4. `Duq HUD` remained on `Ready` during open text turns before `ui_task` started.

## What Changes

- **Single-Call Orchestrator-to-`ui_task` Contract**: Update `UITaskTool`, `node_exec`, `bash`, and `internal/persona/agent.md` so `models.Default` invokes `ui_task` directly in a single call with a 1-sentence outcome goal without `node_exec`/`bash` wrappers, while `host_exec(background=true)` retries empty cold-start AT-SPI2 snapshots.
- **RAII UI Session Start & Explicit `end_session` Teardown**: Add additive `end_session` to `ScreenWindowsRequest` and `BrowserTabsRequest` (`proto/duq/ui/v1/ui.proto`), start `TouchActSession` at `t=0ms` on `ScreenWindows` / `BrowserTabs(list)`, and call `EndActSession` immediately when `ui_task` finishes.
- **Linux GDK Workarea Screen Border & Focus Guard**: Frame the `6px` amber border around GDK monitor `workarea` (visible inside top panel and dock, matching Windows `SPI_GETWORKAREA`) and never steal X11 focus when `acting` toggles on an already-expanded `Duq HUD`.
- **Immediate `Thinking` Badge in `Duq HUD`**: Display `Thinking` / `Working on your request…` immediately while a text turn is open.

## Capabilities

### Modified Capabilities
- `device-actions`: Direct single-call `ui_task` contract, `ScreenWindows` session start + `end_session` teardown, cold-start AT-SPI2 snapshot readiness, Linux GDK workarea border without focus stealing, and `Duq HUD` open-turn `Thinking` state.
- `browser`: `BrowserTabs(list)` session start and `end_session` teardown when `ui_task` completes (including `keep_opened_tabs=true`).

## Impact

- `proto/duq/ui/v1/ui.proto`, `internal/gen/duq/ui/v1`, `internal/ui`, `internal/ui/wire`
- `internal/ui/tools`, `internal/nodes/manager`, `internal/nest/tools`, `internal/persona`
- `pkg/node/local`, `internal/node/host`, `internal/node/voice`

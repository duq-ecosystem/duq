# device-actions Specification

## Purpose

Enables Duq to inspect desktop windows, read semantic OS accessibility trees (`@e1..@eN`) paired with on-demand Set-of-Marks screenshots, and execute fast batched GUI actions across paired Linux and Windows `duq-node` devices and virtual server displays (`duq nest`), with Duck HUD visual overlays and instant physical mouse/keyboard takeover.

## Requirements

### Requirement: Cross-platform desktop window listing, UI-tree + Set-of-Marks snapshots, and batched actions
`proto/duq/ui/v1/ui.proto`, `NodeService`, and `NestService` SHALL define `ScreenWindows`, `ScreenSnapshot`, and `ScreenAct` behind 3-method `nodes.Screen` and `nest.Screen` ports (`A-4`) over `internal/ui`. Only `pkg/node/local` and `internal/nest/host` (`A-3`) SHALL import `github.com/duq-ecosystem/cua/desktop` (`CGO_ENABLED=0`: Windows UIA/Win32, Linux X11+`AT-SPI2`, and Wayland portals), returning `@e1..@eN` trees or `codes.FailedPrecondition` (`A-14`).

#### Scenario: Duq inspects and operates a desktop application on a paired node
- **GIVEN** a paired online desktop `duq-node` (`laptop` on Linux X11 or Wayland, or `pc` on Windows) running an active graphical session
- **WHEN** the owner asks Duq to inspect open windows, read what is on screen, and perform a multi-step GUI interaction
- **THEN** Duq calls `screen_windows`, `screen_snapshot`, and `screen_act` targeting that node without approval cards, receives `@e1..@eN` UI tree elements (and a Set-of-Marks JPEG frame `<=1280px` when `vision=true`), executes the action batch locally, and answers with the updated screen outcome

#### Scenario: Pipeline: Screen RPCs round-trip over node and nest tunnels and report headless hosts honestly
- **WHEN** `nodes/link.Link` and `nest/link.Link` call `ScreenWindows`, `ScreenSnapshot` (full and cropped, with and without `vision=true`), and `ScreenAct` over `bufconn` against a configured runner and against a headless runner without a display
- **THEN** configured peers round-trip window lists, `@e1..@eN` elements, JPEG frame bytes, and `ActResult` snapshots, while displayless peers return `codes.FailedPrecondition` mapped to a descriptive tool error

### Requirement: Shared control with Duck HUD visual guidance and instant human takeover
`pkg/node/local`, `internal/node/host`, and native overlays SHALL frame monitor workareas (`SPI_GETWORKAREA` / GDK `workarea`, without stealing focus when expanded), show `Thinking` on open text turns, start `ActStateWorking` on `ScreenWindows`/`BrowserTabs`, soft-pause/auto-resume via `Hooks.OnPause`, halt on clicks/sustained motion/`Esc×2`/`Stop`, and conclude immediately on `end_session`.

#### Scenario: Owner interrupts an active screen batch by moving the mouse
- **GIVEN** an active `screen_act` multi-step GUI batch running on a paired desktop `duq-node` with Duck HUD and the click-through workarea screen border visible
- **WHEN** the owner physically clicks a mouse button, sustains pointer movement beyond the soft-pause window, presses `Esc` twice, or clicks Stop on Duck HUD mid-batch
- **THEN** `duq-node` stops remaining batch steps immediately, updates Duck HUD to takeover state, and returns `interrupted=true` with the step index where control was yielded back to the owner

#### Scenario: Pipeline: Duck HUD broadcasts step highlights and halts ScreenAct on human takeover signal
- **GIVEN** a `HudServer` subscribed via SSE/WS and a `ScreenRunner` wired with Duck HUD step, pause, and human-takeover interruption callbacks
- **WHEN** `ScreenAct` runs a 3-step batch and human takeover or `stop_act` fires after step 1
- **THEN** SSE subscribers receive the step-1 HUD highlight payload, step 2 and step 3 do not execute, the HUD highlight clears on exit, and `ActResult` reports `Completed == 1` and `Interrupted == true`

#### Scenario: Pipeline: Persistent UI session holds Duck HUD and screen border across inter-step thinking and soft-pause auto-resume
- **GIVEN** a `HudServer` configured with `ActSessionHold > 0` and an attached `HudDesktop`
- **WHEN** a UI step completes while the agent prepares the next step, a subsequent batch triggers `OnPause(true)` then `OnPause(false)` on an accidental mouse nudge, and the session finally ends
- **THEN** `HudServer` keeps `HudDesktop` in acting layout (`ActStateWorking`) across the inter-step gap without collapsing the screen border, broadcasts `ActStatePaused` during soft pause and returns to `ActStateActive` on auto-resume, and transitions to `ActStateDone` before clearing once the session ends

#### Scenario: Pipeline: ScreenWindows and BrowserTabs start UI session presence on entry and end it immediately on end_session
- **GIVEN** `pkg/node/local.Screen` and `pkg/node/local.Browser` wired to a `HudServer` with `ActSessionHold > 0`
- **WHEN** `ScreenWindows` or `BrowserTabs(op="list")` runs at the start of `ui_task`, followed by `ScreenWindows(EndSession: true)` or `BrowserTabs(EndSession: true)` on `ui_task` completion
- **THEN** `HudServer` enters `ActStateWorking` (`acting=true`) immediately on initial window/tab inspection and transitions immediately to `ActStateDone` without waiting for the 12-second `ActSessionHold` timeout on `EndSession: true`

### Requirement: Built-in screen tools with unified target routing and Consequences false
`internal/ui/tools` SHALL expose `screen_windows`, `screen_snapshot`, and `screen_act` with `Consequences: false` (`A-12`) and zero `cua` imports, routing `target="nest"` to `nest.Screen` and paired node slugs or UUIDs to `nodes.Screen`, and attaching Set-of-Marks or cropped JPEG bytes to `tools.Result.Blobs` whenever `vision=true`.

#### Scenario: Pipeline: Built-in screen tools execute without approval cards and return vision blobs
- **GIVEN** `uitools` wired with in-memory `nest.Screen` and `nodes.Screen` behind `approval.Gate`
- **WHEN** `screen_windows`, `screen_snapshot` (`vision=true`, optional crop rect), and `screen_act` are called for `"nest"` and a paired node
- **THEN** all three tools execute with `Consequences: false` without pending approval cards, route to the requested target, attach JPEG `tools.Blob` entries when `vision=true`, and format `Interrupted: true` outcomes clearly for the model

### Requirement: Pre-seeded native MCP desktop and cross-domain UI executor
`ui_task` (`Consequences: false`, optional `keep_opened_apps`) SHALL run `domain="screen"` and `domain="all"` (`browser_*`, `screen_*`, and target-pinned `host_exec` when wired) in one `CheapEngine.Step`, pre-seeding `ScreenWindows`, snapping and auto-closing `host_exec(background=true)` windows via `WindowsRequest.CloseWindowIDs` unless `keep_open` or `keep_opened_apps`, tolerating `exec.ErrWaitDelay`, and halting as `status=interrupted` on `ui.ActResult.Interrupted`.

#### Scenario: Pipeline: Pre-seeded ui_task halts desktop execution immediately on human takeover or owner gate
- **GIVEN** `UITaskTool` wired with an in-memory `nodes.Screen` and a scripted `CheapEngine`
- **WHEN** `screen_act` inside `ui_task(domain="screen")` returns a typed `ui.ActResult{Interrupted: true, InterruptReason: "owner moved mouse"}`, and when `CheapEngine` encounters a 2FA gate and reports `[NEEDS_OWNER]`
- **THEN** `ui_task` halts further UI actions immediately and returns `IsError: false` with `status=interrupted` (carrying the typed `InterruptReason`) or `status=needs_owner` respectively

#### Scenario: Pipeline: ui_task domain all pre-seeds desktop state, launches apps via host_exec with auto-snapshot, and completes in one step
- **GIVEN** `UITaskTool` wired with `nodes.Browser`, `nodes.Screen`, and `nodes.DeviceActions` for a paired node and a scripted `CheapEngine`
- **WHEN** `ui_task(domain="all")` runs a cross-domain workflow reading pre-seeded window/tab state, launching a GUI app via `host_exec(background=true)`, acting on its auto-captured `@e1..@eN` snapshot, opening a temporary browser tab, and returning a final summary
- **THEN** all calls execute within one native `CheapEngine.Step` over a uniform tool list, `host_exec(background=true)` returns the newly opened window's `@e1..@eN` snapshot in one call, every call is pinned to the target node, and temporary desktop windows and browser tabs opened during the task are closed automatically on completion

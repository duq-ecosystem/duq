## MODIFIED Requirements

### Requirement: Shared control with Duck HUD visual guidance and instant human takeover
`pkg/node/local`, `internal/node/host`, and native overlays SHALL drive **Duck HUD** and a click-through screen border across active UI sessions (`ActStateActive`, `ActStateWorking`, `ActStatePaused`), broadcasting step targets, soft-pausing and auto-resuming via `cua/desktop` `Hooks.OnPause`, and halting on physical clicks, sustained motion, `Esc×2`, or HUD `Stop` with `Interrupted: true` and a fresh `Snapshot`.

#### Scenario: Owner interrupts an active screen batch by moving the mouse
- **GIVEN** an active `screen_act` multi-step GUI batch running on a paired desktop `duq-node` with Duck HUD and the click-through screen border visible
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

### Requirement: Delegated multi-step desktop screen executor with human-takeover propagation
`ui_task` (`Consequences: false`) SHALL support `domain="screen"` and cross-domain `domain="all"` (`browser_*` plus `screen_*` pinned to one target) over `CheapEngine`, propagating typed `ui.ActResult.Interrupted` / `InterruptReason` immediately as `status=interrupted`, auto-closing temporary task-opened browser tabs on `completed` unless `keep_opened_tabs=true`, and returning `status=needs_owner` at owner gates.

#### Scenario: Pipeline: ui_task halts desktop execution immediately on human takeover or owner gate
- **GIVEN** `UITaskTool` wired with an in-memory `nodes.Screen` and a scripted `CheapEngine`
- **WHEN** `screen_act` inside `ui_task(domain="screen")` returns a typed `ui.ActResult{Interrupted: true, InterruptReason: "owner moved mouse"}`, and when `CheapEngine` encounters a 2FA gate and invokes `ui_finish(status="needs_owner", ...)`
- **THEN** `ui_task` halts further UI actions immediately and returns `IsError: false` with `status=interrupted` (carrying the typed `InterruptReason`) or `status=needs_owner` respectively

#### Scenario: Pipeline: ui_task domain all executes continuous cross-domain browser and screen workflow in one chunk
- **GIVEN** `UITaskTool` wired with both `nodes.Browser` and `nodes.Screen` for a paired node and a scripted `CheapEngine`
- **WHEN** `ui_task(domain="all")` runs a 6-call cross-domain workflow opening a browser tab, inspecting and acting in the browser, inspecting and acting on a desktop window, and calling `ui_finish(status="completed")`
- **THEN** all 6 UI calls execute within a single `CheapEngine.Step` chunk without checkpoint interruption, every browser and screen call is pinned to the target node, and temporary browser tabs opened during the task are closed automatically on completion

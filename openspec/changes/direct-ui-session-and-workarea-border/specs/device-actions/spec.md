## MODIFIED Requirements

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

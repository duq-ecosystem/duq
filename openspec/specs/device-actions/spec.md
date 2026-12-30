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
Inside Duq's node host adapter (`pkg/node/local` + `internal/node/host/hud.go`), `ScreenAct` SHALL wire generic step and interruption callbacks to **Duck HUD**, broadcasting the active step label and target bounding box and monitoring physical mouse drift, `Esc×2`, and HUD stop clicks. Upon human takeover, `ScreenAct` SHALL halt before the next step, clear the HUD highlight, and return `Interrupted: true` with completed steps and a fresh `Snapshot`.

#### Scenario: Owner interrupts an active screen batch by moving the mouse
- **GIVEN** an active `screen_act` multi-step GUI batch running on a paired desktop `duq-node` with Duck HUD visible
- **WHEN** the owner physically moves the mouse away from the agent's target trajectory (or presses `Esc` twice / clicks Stop on Duck HUD) mid-batch
- **THEN** `duq-node` stops remaining batch steps immediately, updates Duck HUD, and returns `interrupted=true` with the step index where control was yielded back to the owner

#### Scenario: Pipeline: Duck HUD broadcasts step highlights and halts ScreenAct on human takeover signal
- **GIVEN** a `HudServer` subscribed via SSE/WS and a `ScreenRunner` wired with Duck HUD step and physical-pointer / `stop_act` interruption callbacks
- **WHEN** `ScreenAct` runs a 3-step batch and human mouse displacement or `stop_act` fires after step 1
- **THEN** SSE subscribers receive the step-1 HUD highlight payload, step 2 and step 3 do not execute, the HUD highlight clears on exit, and `ActResult` reports `Completed == 1` and `Interrupted == true`

### Requirement: Built-in screen tools with unified target routing and Consequences false
`internal/ui/tools` SHALL expose `screen_windows`, `screen_snapshot`, and `screen_act` with `Consequences: false` (`A-12`) and zero `cua` imports, routing `target="nest"` to `nest.Screen` and paired node slugs or UUIDs to `nodes.Screen`, and attaching Set-of-Marks or cropped JPEG bytes to `tools.Result.Blobs` whenever `vision=true`.

#### Scenario: Pipeline: Built-in screen tools execute without approval cards and return vision blobs
- **GIVEN** `uitools` wired with in-memory `nest.Screen` and `nodes.Screen` behind `approval.Gate`
- **WHEN** `screen_windows`, `screen_snapshot` (`vision=true`, optional crop rect), and `screen_act` are called for `"nest"` and a paired node
- **THEN** all three tools execute with `Consequences: false` without pending approval cards, route to the requested target, attach JPEG `tools.Blob` entries when `vision=true`, and format `Interrupted: true` outcomes clearly for the model

### Requirement: Delegated multi-step desktop screen executor with human-takeover propagation
`ui_task` (`Consequences: false`) SHALL support `domain="screen"` over `ScreenTools` and `CheapEngine`, observing typed `ui.ActResult.Interrupted` / `InterruptReason` directly without text parsing to propagate Duck HUD shared-control interruptions immediately as `status=interrupted`, and terminating with `status=needs_owner` when `CheapEngine` calls `ui_finish(status="needs_owner", ...)` at credential or confirmation gates.

#### Scenario: Pipeline: ui_task halts desktop execution immediately on human takeover or owner gate
- **GIVEN** `UITaskTool` wired with an in-memory `nodes.Screen` and a scripted `CheapEngine`
- **WHEN** `screen_act` inside `ui_task(domain="screen")` returns a typed `ui.ActResult{Interrupted: true, InterruptReason: "owner moved mouse"}`, and when `CheapEngine` encounters a 2FA gate and invokes `ui_finish(status="needs_owner", ...)`
- **THEN** `ui_task` halts further UI actions immediately and returns `IsError: false` with `status=interrupted` (carrying the typed `InterruptReason`) or `status=needs_owner` respectively

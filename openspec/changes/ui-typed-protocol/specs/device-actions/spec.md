## MODIFIED Requirements

### Requirement: Cross-platform desktop window listing, UI-tree + Set-of-Marks snapshots, and batched actions
`proto/duq/ui/v1/ui.proto`, `NodeService`, and `NestService` SHALL define `ScreenWindows`, `ScreenSnapshot`, and `ScreenAct` behind 3-method `nodes.Screen` and `nest.Screen` ports (`A-4`) over `internal/ui`. Only `pkg/node/local` and `internal/nest/host` (`A-3`) SHALL import `github.com/duq-ecosystem/cua/desktop` (`CGO_ENABLED=0`: Windows UIA/Win32, Linux X11+`AT-SPI2`, and Wayland portals), returning `@e1..@eN` trees or `codes.FailedPrecondition` (`A-14`).

#### Scenario: Duq inspects and operates a desktop application on a paired node
- **GIVEN** a paired online desktop `duq-node` (`laptop` on Linux X11 or Wayland, or `pc` on Windows) running an active graphical session
- **WHEN** the owner asks Duq to inspect open windows, read what is on screen, and perform a multi-step GUI interaction
- **THEN** Duq calls `screen_windows`, `screen_snapshot`, and `screen_act` targeting that node without approval cards, receives `@e1..@eN` UI tree elements (and a Set-of-Marks JPEG frame `<=1280px` when `vision=true`), executes the action batch locally, and answers with the updated screen outcome

#### Scenario: Pipeline: Screen RPCs round-trip over node and nest tunnels and report headless hosts honestly
- **WHEN** `nodes/link.Link` and `nest/link.Link` call `ScreenWindows`, `ScreenSnapshot` (full and cropped, with and without `vision=true`), and `ScreenAct` over `bufconn` against a configured runner and against a headless runner without a display
- **THEN** configured peers round-trip window lists, `@e1..@eN` elements, JPEG frame bytes, and `ActResult` snapshots, while displayless peers return `codes.FailedPrecondition` mapped to a descriptive tool error

### Requirement: Delegated multi-step desktop screen executor with human-takeover propagation
`ui_task` (`Consequences: false`) SHALL support `domain="screen"` over `ScreenTools` and `CheapEngine`, observing typed `ui.ActResult.Interrupted` / `InterruptReason` directly without text parsing to propagate Duck HUD shared-control interruptions immediately as `status=interrupted`, and terminating with `status=needs_owner` when `CheapEngine` calls `ui_finish(status="needs_owner", ...)` at credential or confirmation gates.

#### Scenario: Pipeline: ui_task halts desktop execution immediately on human takeover or owner gate
- **GIVEN** `UITaskTool` wired with an in-memory `nodes.Screen` and a scripted `CheapEngine`
- **WHEN** `screen_act` inside `ui_task(domain="screen")` returns a typed `ui.ActResult{Interrupted: true, InterruptReason: "owner moved mouse"}`, and when `CheapEngine` encounters a 2FA gate and invokes `ui_finish(status="needs_owner", ...)`
- **THEN** `ui_task` halts further UI actions immediately and returns `IsError: false` with `status=interrupted` (carrying the typed `InterruptReason`) or `status=needs_owner` respectively

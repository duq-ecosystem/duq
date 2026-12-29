## ADDED Requirements

### Requirement: Server virtual-display screen operations over nest
`internal/nest` SHALL define the 3-method `nest.Screen` interface (`ScreenWindows`, `ScreenSnapshot`, `ScreenAct`, `A-4`), served over `duq.nest.v1.NestService` by `internal/nest/daemon` and `internal/nest/host` via `github.com/duq-ecosystem/cua/desktop` when a virtual display (`DISPLAY` / `WAYLAND_DISPLAY`, such as `Xvfb`) is active on the server host, and returning `codes.FailedPrecondition` when none is running.

#### Scenario: Pipeline: Nest link and daemon serve ScreenWindows, ScreenSnapshot, and ScreenAct
- **GIVEN** `nestlink.Link` and `nestdaemon.Run` connected in one process
- **WHEN** `ScreenWindows`, `ScreenSnapshot`, and `ScreenAct` are called with an active screen runner and with a displayless host
- **THEN** the active runner returns windows, `@e1..@eN` UI tree + JPEG bytes, and `ActResult`, while the displayless host returns `FailedPrecondition`

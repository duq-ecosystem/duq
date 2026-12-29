# Proposal: device-actions

## Why

While `node-device-actions` gave Duq directory listing and shell execution on paired nodes, Duq still cannot perceive desktop windows/UI trees, view Set-of-Marks screen frames, or execute fast batched GUI interactions with human-in-the-loop shared control on Linux and Windows devices (`duq-node`) or virtual server displays (`duq nest`).

## What Changes

- Extend the project-agnostic **`github.com/duq-ecosystem/cua`** library with subpackage `cua/desktop` (`CGO_ENABLED=0` cross-compiled, containing zero Duq-specific concepts or dependencies):
  - **Linux driver**: queries semantic widget hierarchies via `AT-SPI2` over session D-Bus (`github.com/godbus/dbus/v5`), enumerates/focuses windows, and performs frame capture and pointer/keyboard injection across Wayland (`org.freedesktop.portal.ScreenCast` + `org.freedesktop.portal.RemoteDesktop` / `uinput` fallback) and X11 (including headless `Xvfb`).
  - **Windows driver**: queries the Windows UI Automation hierarchy via pure-Go `syscall` COM bindings against `UIAutomationCore.dll` (`CGO_ENABLED=0`), enumerates/focuses windows, captures desktop/window frames via Win32 GDI, injects pointer/keyboard actions via `SendInput`, and reads `GetCursorPos` for physical pointer tracking.
- Extend Duq's own library-agnostic `internal/ui`, `proto/duq/ui/v1/ui.proto`, `duq.node.v1.NodeService`, and `duq.nest.v1.NestService` with `ScreenWindows`, `ScreenSnapshot`, and `ScreenAct` RPCs behind 3-method port interfaces `nodes.Screen` and `nest.Screen` (`A-4`), translating to `cua/desktop` exclusively inside `pkg/node/local` and `internal/nest/host` (`only-cua` `depguard` rule, `A-3`) and returning `codes.FailedPrecondition` when no display session is available (`A-14`).
- Wire **Shared Control** into **Duck HUD** (`internal/node/host/hud.go`) inside Duq's host adapter: pass generic `OnStep` and `ShouldInterrupt` callbacks into the `cua/desktop` adapter so active `ScreenAct` batches render target element highlight overlays and live step status on Duck HUD and halt immediately (`Interrupted: true` with completed step count and fresh `Snapshot`) when the owner physically moves the mouse, presses `Escape` twice (`Esc×2`), or triggers stop from the HUD.
- Expose built-in tools `screen_windows`, `screen_snapshot`, and `screen_act` (`Consequences: false`, unified `target` accepting `"nest"` or any paired node slug/UUID) in `internal/ui/tools` with zero `cua` imports.

## What is stored

- Zero new Postgres tables.
- Optional Wayland XDG Desktop Portal session restore tokens are stored locally in the caller-supplied host state directory so the compositor does not re-prompt after the owner's initial grant.

## What is deliberately absent

- No Duq/HUD concepts inside `github.com/duq-ecosystem/cua/desktop`, and no `cua` types or imports outside `pkg/node/local` and `internal/nest/host` in `duq`.
- No command/output secret-scrubbing or censorship filters.
- No local LLM/VLM/ONNX grounding model on `duq-node` (`A-8`).
- No continuous background video stream to the server or third-party cloud; frames remain local until an explicit snapshot or crop is requested.
- Mobile Android `AccessibilityService` (`DUQ-40`) is delivered separately in `duq-android` behind the library-agnostic `pkg/node.ScreenRunner` contract.

## Capabilities

### New Capabilities
- `device-actions`: Desktop window management, structural UI-tree + Set-of-Marks screen snapshots, and fast batched GUI actions (`screen_windows`, `screen_snapshot`, `screen_act`) with Duck HUD visual guidance and instant mouse/keyboard human takeover across `duq-node` and `duq nest`.

### Modified Capabilities
- `nest`: 3-method `nest.Screen` port interface and `ScreenWindows`, `ScreenSnapshot`, `ScreenAct` RPCs on `NestService`.

## Impact

- Open-source library addition: `github.com/duq-ecosystem/cua/desktop` (zero Duq coupling).
- Affected `duq` files and packages: `proto/duq/ui/v1/ui.proto`, `proto/duq/node/v1/node.proto`, `proto/duq/nest/v1/nest.proto`, `internal/ui`, `internal/ui/tools`, `internal/nest`, `internal/nest/link`, `internal/nest/daemon`, `internal/nest/host`, `internal/nodes`, `internal/nodes/link`, `internal/node/host`, `pkg/node`, `pkg/node/local`, `cmd/duq`, `cmd/duq-node`, `go.mod`, `.golangci.yaml`, `docs/capabilities.md`, `AGENTS.md`.

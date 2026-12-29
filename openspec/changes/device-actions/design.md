# Design: device-actions

## Context

See `proposal.md` for motivation. This change builds directly on `browser` (`github.com/duq-ecosystem/cua` core types, `proto/duq/cua/v1/cua.proto`, and ephemeral multimodal `tools.Result.Blobs`) to add OS-level desktop perception, batched input execution, and Skydive-style shared control over `duq-node` (Linux and Windows) and `duq nest` (Linux virtual displays).

Key constraints:
- `Dockerfile` cross-compiles `duq-node-windows-amd64.exe` and `duq-node-linux-arm64` from Linux with `CGO_ENABLED=0`; therefore `cua/desktop` MUST compile cleanly with `CGO_ENABLED=0` across Linux (`amd64`, `arm64`) and Windows (`amd64`).
- `pkg/node` MUST remain machine-free (`A-3`), interacting with `cua/desktop` through a platform-agnostic `ScreenRunner` interface implemented in `pkg/node/local` and `internal/node/host`.
- `duq-node` runs no local VLM/LLM (`A-8`); speed comes from structural OS Accessibility Trees (`AT-SPI2` / Win32 `UIA`) first, on-demand Set-of-Marks / region-cropped JPEG frames second, and local millisecond action batching with event-driven UI settle detection (`A-18`).

## Goals / Non-Goals

**Goals:**
- Implement `github.com/duq-ecosystem/cua/desktop` (`CGO_ENABLED=0`) for Linux (Wayland + X11) and Windows (Win32 + COM UIA).
- Deliver `screen_windows`, `screen_snapshot`, and `screen_act` (`Consequences: false`) across `duq-node` and `duq nest` using the exact same `@e1..@eN` element reference grammar and `Act` batch semantics as `cua/browser`.
- Integrate live visual feedback and instant physical human takeover (`ShouldInterrupt`) with **Duck HUD** (`internal/node/host/hud.go`).

**Non-Goals:**
- Android `AccessibilityService` (`DUQ-40`), which will implement `pkg/node.ScreenRunner` in `duq-android` in its own mobile change.
- Output censorship or command argument secret-scrubbing.
- Continuous cloud video streaming when no turn is inspecting the screen.

## Decisions

### 1. `github.com/duq-ecosystem/cua/desktop` (`CGO_ENABLED=0` OS drivers)
- **Unified Desktop Interface:**
  - `Windows(ctx) ([]Window, error)` & `FocusWindow(ctx, id string) error` (`Window`: `ID`, `Title`, `App`, `Focused`, `Bounds Rect`, `Monitor int`).
  - `Snapshot(ctx, SnapshotOptions{ WindowID string, Vision bool, Marks bool, Crop *Rect, MaxEdge int }) (cua.Snapshot, error)`.
  - `Act(ctx, steps []cua.Action, hooks cua.Hooks) (cua.ActResult, error)`.
- **Linux implementation (`//go:build linux`):**
  - **Accessibility Tree (`AT-SPI2`):** pure-Go D-Bus client (`github.com/godbus/dbus/v5`) connecting to the accessibility bus (`org.a11y.Bus.GetAddress` -> `org.a11y.atspi.Registry`), walking active/targeted application trees (`Accessible`, `Component.GetExtents` in screen coords, `Action`, `EditableText`, `State`), pruning invisible/container-only nodes into `@e1..@eN`.
  - **Display & Input (Wayland + X11):**
    - On Wayland (`WAYLAND_DISPLAY != ""`): negotiates `org.freedesktop.portal.ScreenCast` + `org.freedesktop.portal.RemoteDesktop` over session D-Bus (`godbus`), persisting the portal `restore_token` locally so the owner approves once; injects pointer/key events via `RemoteDesktop.NotifyPointer*` / `NotifyKeyboardKeysym` (with `uinput` fallback when running with input permissions) and grabs frames via `org.freedesktop.portal.Screenshot` / PipeWire node helper.
    - On X11 (`DISPLAY != ""`, including `Xvfb` on `duq nest`): pure-Go X11 wire protocol (`github.com/jezek/xgb` with `xproto`, `xinerama`, `xtest`) for zero-CGO `GetImage` frame capture, `_NET_CLIENT_LIST` window management, `XTestFakeMotionEvent`/`XTestFakeButtonEvent`/`XTestFakeKeyEvent` input injection, and `QueryPointer` physical mouse tracking!
- **Windows implementation (`//go:build windows`, `CGO_ENABLED=0`):**
  - **Accessibility Tree (`UIAutomationCore.dll`):** pure-Go `syscall.NewLazyDLL` COM vtable bindings (`CoCreateInstance` `CLSID_CUIAutomation8` / `CLSID_CUIAutomation`, `ElementFromHandle` / `GetRootElement`, `CreateCacheRequest` + `FindAllBuildCache` for single-cross-process-call subtree retrieval of `ControlType`, `Name`, `Value`, `BoundingRectangle`, `IsEnabled`, `IsOffscreen`) — avoiding slow per-node COM round-trips.
  - **Capture & Input:** DPI-aware (`PER_MONITOR_AWARE_V2`) GDI `BitBlt` (`CAPTUREBLT`) screen/crop capture into RGBA -> `cua.RenderMarks` JPEG, `EnumWindows` / `SetForegroundWindow` window control, `SendInput` (`MOUSEEVENTF_ABSOLUTE | MOUSEEVENTF_VIRTUALDESK`, `KEYEVENTF_UNICODE` + virtual keys), and `GetCursorPos` before/between steps to detect owner mouse movement (`> 12px` from expected agent cursor position).

### 2. Shared Control & Duck HUD Integration (`internal/node/host/hud.go`)
- Extend `HudView` / `HudUpdate` in `internal/node/host/hud.go` with optional `ActStep string` (e.g., `"Clicking 'Export' (@e4)"`) and `ActTarget *Rect` (`x, y, w, h`), plus a `"stop_act"` action on `POST /<token>/action` (rendered as an instant **Stop (Esc×2)** pill in Duck HUD `ui/app.js` whenever `ActStep != ""`).
- Maintain an atomic `actInterrupted` flag in `HudServer` toggled by `"stop_act"`, double-`Escape` detection, or physical cursor drift (`|actual - lastAgentPos| > 12px` sampled in `ShouldInterrupt`).
- When `ShouldInterrupt` returns `true`, `cua/desktop.Act` aborts immediately before injecting the next event, `OnStep` clears `ActStep` on `defer`, and the model receives `Interrupted: true` with the exact step count completed and the current `Snapshot` so it yields gracefully without fighting the owner's hand.

### 3. Port and Linter Boundaries (`A-2`, `A-3`, `A-4`)
- `proto/duq/cua/v1/cua.proto` adds `Window`, `ScreenWindowsRequest`, `ScreenWindowsResponse`, `ScreenSnapshotRequest`, and `ScreenActRequest` (reusing `Rect`, `Element`, `Snapshot`, `Action`, `ActResult` from `browser`).
- `internal/nodes` adds 3-method `type Screen interface` and `internal/nest` adds 3-method `type Screen interface` (`ScreenWindows`, `ScreenSnapshot`, `ScreenAct`), keeping every interface `<= 5` methods (`A-4`).
- `internal/cua/tools` adds `screen_windows`, `screen_snapshot`, and `screen_act` (`Consequences: false`), sharing target resolution (`"nest"` vs node slug/UUID) and multimodal `tools.Result.Blobs` attachment with the browser tools.

## Risks / Trade-offs

- **[Wayland first-use permission dialog]** → Persisting the XDG Desktop Portal `restore_token` in the node's local state directory ensures the compositor prompts the owner only once; if the owner declines, `Screen*` returns `FailedPrecondition` explaining that desktop portal permission was denied.
- **[Custom-drawn / Canvas / Game UIs with empty `AT-SPI2` or `UIA` trees]** → `screen_snapshot(vision=true, crop=...)` captures the actual pixels, and `screen_act` accepts direct `(x, y)` coordinates alongside `@eN` refs, seamlessly falling back to vision grounding on any multimodal engine.
- **[Windows UIPI (elevated Administrator windows)]** → When `duq-node` runs in user context and targets an elevated window where `SendInput` is blocked by Windows UIPI, `cua/desktop` detects the `SendInput` zero-inserted count and returns an explicit error instead of silently succeeding.

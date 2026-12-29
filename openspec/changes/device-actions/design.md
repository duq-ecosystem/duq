# Design: device-actions

## Context

See `proposal.md` for motivation. This change builds on `browser` (`internal/ui`, `proto/duq/ui/v1/ui.proto`, `github.com/duq-ecosystem/cua` core types, and ephemeral multimodal `tools.Result.Blobs`) to add OS-level desktop perception, batched input execution, and Skydive-style shared control over `duq-node` (Linux and Windows) and `duq nest` (Linux virtual displays).

Key constraints:
- **Two-way decoupling:** `github.com/duq-ecosystem/cua/desktop` knows nothing about `duq`, `duq-node`, or Duck HUD (exposing only neutral OS window/tree/input primitives and generic `cua.Hooks{OnStep, ShouldInterrupt}`), while `duq`'s core, ports, `pkg/node`, `internal/ui`, and `proto/duq/ui/v1` know nothing about `cua` (`depguard` rule `only-cua` restricts `github.com/duq-ecosystem/cua/...` imports strictly to `pkg/node/local` and `internal/nest/host`).
- `Dockerfile` cross-compiles `duq-node-windows-amd64.exe` and `duq-node-linux-arm64` from Linux with `CGO_ENABLED=0`; therefore `cua/desktop` MUST compile cleanly with `CGO_ENABLED=0` across Linux (`amd64`, `arm64`) and Windows (`amd64`).
- `pkg/node` MUST remain machine-free (`A-3`), interacting with host desktop execution through a library-agnostic `ScreenRunner` interface implemented in `pkg/node/local`.
- `duq-node` runs no local VLM/LLM (`A-8`); speed comes from structural OS Accessibility Trees (`AT-SPI2` / Win32 `UIA`) first, on-demand Set-of-Marks / region-cropped JPEG frames second, and local millisecond action batching with event-driven UI settle detection (`A-18`).

## Goals / Non-Goals

**Goals:**
- Implement project-agnostic `github.com/duq-ecosystem/cua/desktop` (`CGO_ENABLED=0`) for Linux (Wayland + X11) and Windows (Win32 + COM UIA).
- Deliver `screen_windows`, `screen_snapshot`, and `screen_act` (`Consequences: false`) across `duq-node` and `duq nest` behind `internal/ui` and `nodes.Screen` / `nest.Screen`.
- Wire Duck HUD live visual feedback and instant physical mouse/`Esc×2` takeover cleanly inside `duq`'s host adapter (`pkg/node/local` + `internal/node/host/hud.go`).

**Non-Goals:**
- Android `AccessibilityService` (`DUQ-40`), which will implement `pkg/node.ScreenRunner` in `duq-android` without touching `cua/desktop`.
- Output censorship or command argument secret-scrubbing.
- Continuous cloud video streaming when no turn is inspecting the screen.

## Decisions

### 1. Project-agnostic `github.com/duq-ecosystem/cua/desktop` (`CGO_ENABLED=0` OS drivers)
- **Unified Desktop Interface:**
  - `Windows(ctx) ([]Window, error)` & `FocusWindow(ctx, id string) error` (`Window`: `ID`, `Title`, `App`, `Focused`, `Bounds Rect`, `Monitor int`).
  - `Snapshot(ctx, SnapshotOptions{ WindowID string, Vision bool, Marks bool, Crop *Rect, MaxEdge int }) (cua.Snapshot, error)`.
  - `Act(ctx, snapshotID string, steps []cua.Action, vision bool, hooks cua.Hooks) (cua.ActResult, error)`.
  - `CursorPos() (x, y int, ok bool)`.
- **Linux implementation (`//go:build linux`):**
  - `AT-SPI2` over session D-Bus (`github.com/godbus/dbus/v5`) pruning invisible/container-only widgets into `@e1..@eN`.
  - Wayland (`org.freedesktop.portal.ScreenCast` + `org.freedesktop.portal.RemoteDesktop` over `godbus` with caller-provided `StateDir` for `restore_token`, plus `uinput` fallback) and X11 (`github.com/jezek/xgb` pure-Go `xproto`/`xinerama`/`xtest` for `GetImage`, `_NET_CLIENT_LIST`, `XTestFake*`, and `QueryPointer`, including headless `Xvfb`).
- **Windows implementation (`//go:build windows`, `CGO_ENABLED=0`):**
  - `UIAutomationCore.dll` COM vtable bindings via pure-Go `syscall.NewLazyDLL` using `CreateCacheRequest` + `FindAllBuildCache` for single-cross-process-call subtree retrieval.
  - DPI-aware (`PER_MONITOR_AWARE_V2`) GDI `BitBlt` screen/crop capture, `EnumWindows`/`SetForegroundWindow`, `SendInput` (checking inserted event count for UIPI), and `GetCursorPos`.

### 2. Shared Control & Duck HUD Adapter (`internal/node/host/hud.go` + `pkg/node/local`)
- `HudView` / `HudUpdate` in `internal/node/host/hud.go` adds `ActStep string` and `ActTarget *HudRect`, plus `"stop_act"` on `POST /<token>/action` (rendered as a **Stop (Esc×2)** pill in `ui/app.js`).
- `pkg/node/local` adapts `HudServer` callbacks into `cua.Hooks{OnStep, ShouldInterrupt}`, sampling `Driver.CursorPos()` (`|actual - lastAgentPos| > 12px`) and the HUD's atomic stop flag so neither `cua` knows about Duck HUD nor `HudServer` imports `cua`.

### 3. Port and Linter Boundaries (`A-2`, `A-3`, `A-4`)
- `proto/duq/ui/v1/ui.proto` and `internal/ui` add `Window`, `ScreenWindowsRequest`, `ScreenWindowsResponse`, `ScreenSnapshotRequest`, and `ScreenActRequest`.
- `internal/nodes` adds 3-method `nodes.Screen` and `internal/nest` adds 3-method `nest.Screen` (`<= 5` methods, `A-4`).
- `internal/ui/tools` adds `screen_windows`, `screen_snapshot`, and `screen_act` (`Consequences: false`) with zero `cua` imports.

## Risks / Trade-offs

- **[Wayland first-use permission dialog]** → Persisting the XDG Desktop Portal `restore_token` in the node's local state directory prompts the owner once; declining returns `FailedPrecondition`.
- **[Custom-drawn / Canvas / Game UIs with empty `AT-SPI2` or `UIA` trees]** → `screen_snapshot(vision=true, crop=...)` captures pixels and `screen_act` accepts `(x, y)` coordinates alongside `@eN` refs.
- **[Windows UIPI (elevated Administrator windows)]** → `SendInput` zero-inserted return value surfaces an explicit error instead of failing silently.

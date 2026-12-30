# Proposal: Typed UI-Executor Protocol and Native Wayland Hardening

## Why

Two remaining gaps separated the Computer & Browser Use stack (`DUQ-20`, `DUQ-21`, `DUQ-61`) from a 100% zero-fragility ("Kalashnikov") design:
1. Inside `duq` (`internal/ui/tools/task.go`), `ui_task` relied on string scraping in three places: free-form LLM reply prefixes (`DONE:`, `NEXT:`, `NEEDS_OWNER:`, `INTERRUPTED:`), formatted tool-result text parsing (`interrupted=true`, `interrupt_reason="..."`, `\nsnapshot:\n`, `snapshot_id: ...`), and HTTP error substring heuristics (`"answered 400"`, `"image_url"`).
2. Inside `github.com/duq-ecosystem/cua/desktop`, the Linux Wayland portal and `AT-SPI2` backend needed `ScreenCast.SelectSources` stream selection, `XDG_RUNTIME_DIR` Wayland socket auto-discovery, automatic stale-session recovery with `wayland_restore_token`, unique D-Bus bus name (`:1.x`) window ID parsing, and end-to-end D-Bus portal verification (released in `cua v0.1.4`).

## What Changes

- **Upgrade `github.com/duq-ecosystem/cua` to `v0.1.4`** in `go.mod` / `go.sum`, bringing hardened native Linux Wayland (`ScreenCast` + `RemoteDesktop` portal + `AT-SPI2`) alongside X11 and Windows UIA/Win32.
- **Typed `engine.ErrMediaUnsupported` sentinel**:
  - Add `ErrMediaUnsupported` to `internal/engine`.
  - In `internal/engine/native`, wrap HTTP `400`, `415`, and `422` refusals on requests carrying image/file parts so `errors.Is(err, engine.ErrMediaUnsupported)` is `true` while preserving the exact `"the model provider answered <status>: <message>"` error string.
- **Zero-string-scraping `ui_task` protocol in `internal/ui/tools`**:
  - Capture typed `ui.Snapshot` and `ui.ActResult` values directly across `browser_snapshot`, `browser_act`, `screen_snapshot`, and `screen_act` via package-private context observation instead of parsing formatted tool strings.
  - Offer a schema-validated `ui_finish(status, summary)` control tool (`status` in `completed`, `needs_owner`, `interrupted`) inside `ui_task`'s scoped `tools.Provider`, eliminating all magic reply prefixes (`DONE:`, `NEXT:`, `NEEDS_OWNER:`, `INTERRUPTED:`).
  - Switch vision-to-text fallback in `ui_task` exclusively to `errors.Is(err, engine.ErrMediaUnsupported)`, removing all error substring matching.

## Capabilities

### Modified Capabilities

- `engine-native`: Add `ErrMediaUnsupported` to `internal/engine` and mark HTTP `400`/`415`/`422` media rejections in `internal/engine/native` via `errors.Is` while preserving provider refusal error strings.
- `browser`: Update `ui_task` (`domain="browser"`) to use typed `ui.Snapshot`/`ui.ActResult` observation, schema-validated `ui_finish`, and `errors.Is(err, engine.ErrMediaUnsupported)` vision fallback.
- `device-actions`: Upgrade `cua/desktop` to `v0.1.4` (hardened Linux Wayland portal + `AT-SPI2`) and update `ui_task` (`domain="screen"`) to propagate `ui.ActResult.Interrupted` and `ui_finish` without string parsing.

## Impact

- `go.mod`, `go.sum` (`github.com/duq-ecosystem/cua v0.1.4`)
- `internal/engine/engine.go`
- `internal/engine/native/{native.go,wire.go,media_test.go}`
- `internal/ui/tools/{tools.go,browser.go,screen.go,task.go,task_test.go}`
- Zero database migrations, zero new environment variables, zero protobuf changes, zero changes to `.golangci.yaml` import rules (`A-3`).

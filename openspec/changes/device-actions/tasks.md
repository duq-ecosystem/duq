# Tasks: device-actions

## 1. Cross-Platform `cua/desktop` in `github.com/duq-ecosystem/cua`

- [ ] 1.1 Implement Linux `cua/desktop` (`CGO_ENABLED=0`: `AT-SPI2` semantic tree over `github.com/godbus/dbus/v5`, X11 pure-Go `xgb`/`xtest` capture/windows/input/pointer query, and Wayland `org.freedesktop.portal.ScreenCast` + `RemoteDesktop` with persisted `restore_token`), verifying unit and Xvfb integration tests pass in `cua` CI
- [ ] 1.2 Implement Windows `cua/desktop` (`CGO_ENABLED=0`: pure-Go `syscall` COM `UIAutomationCore.dll` cached subtree walker, DPI-aware GDI `BitBlt` screen/crop capture, `EnumWindows`/`SetForegroundWindow`, `SendInput` with UIPI check, and `GetCursorPos` physical mouse drift detector), tag `cua` release, and verify cross-compilation `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...` succeeds

## 2. Shared Control with Duck HUD and Symmetrical `Screen` Ports

- [ ] 2.1 Extend `proto/duq/cua/v1/cua.proto`, `proto/duq/node/v1/node.proto`, and `proto/duq/nest/v1/nest.proto` with `ScreenWindows`, `ScreenSnapshot`, and `ScreenAct`, regenerate `internal/gen`, and implement 3-method `nodes.Screen` and `nest.Screen` across `internal/nodes/*`, `internal/nest/*`, `pkg/node`, and `pkg/node/local`, verifying `Pipeline: Screen RPCs round-trip over node and nest tunnels and report headless hosts honestly` and `Pipeline: Nest link and daemon serve ScreenWindows, ScreenSnapshot, and ScreenAct` pass
- [ ] 2.2 Wire Shared Control in `internal/node/host/hud.go` and `ui/` (`ActStep` status + `ActTarget` highlight box broadcast over SSE/WS, `"stop_act"` button/`Esc×2` handler, and physical pointer drift `ShouldInterrupt` hook into `ScreenRunner`), verifying `Pipeline: Duck HUD broadcasts step highlights and halts ScreenAct on human takeover signal` passes
- [ ] 2.3 Add `screen_windows`, `screen_snapshot`, and `screen_act` (`Consequences: false`, unified `target` routing, Set-of-Marks and crop JPEG `tools.Result.Blobs`) to `internal/cua/tools`, wire in `cmd/duq` and `cmd/duq-node`, update `.golangci.yaml`, `AGENTS.md`, and `docs/capabilities.md`, and verify `golangci-lint run`, `openspec validate --all --strict`, and `go test -short -race -count=1 ./...` pass

## Production verification

- [ ] Deploy to production, upgrade paired desktop nodes (`laptop` and `pc`), verify `screen_windows`, `screen_snapshot` (`@e1..@eN` + `vision=true` Set-of-Marks), `screen_act` batch execution with Duck HUD visual guidance, and instant physical mouse takeover (`interrupted=true`) on live hardware (`A-13`), and archive the `device-actions` OpenSpec change

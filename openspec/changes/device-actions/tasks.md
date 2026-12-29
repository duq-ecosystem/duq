# Tasks: device-actions

## 1. Cross-Platform `cua/desktop` in `github.com/duq-ecosystem/cua` (Zero Duq Coupling)

- [x] 1.1 Implement Linux `cua/desktop` (`CGO_ENABLED=0`, zero Duq references: `AT-SPI2` semantic tree over `github.com/godbus/dbus/v5`, X11 pure-Go `xgb`/`xtest` capture/windows/input/pointer query, and Wayland `org.freedesktop.portal.ScreenCast` + `RemoteDesktop` with caller-supplied `restore_token` directory), verifying unit and Xvfb integration tests pass in `cua` CI
- [x] 1.2 Implement Windows `cua/desktop` (`CGO_ENABLED=0`, zero Duq references: pure-Go `syscall` COM `UIAutomationCore.dll` cached subtree walker, DPI-aware GDI `BitBlt` screen/crop capture, `EnumWindows`/`SetForegroundWindow`, `SendInput` with UIPI check, and `GetCursorPos`), tag `cua` `v0.2.0`, and verify `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...` succeeds

## 2. Library-Agnostic `Screen` Ports, Duck HUD Anti-Corruption Wiring, and Built-In Tools

- [x] 2.1 Extend `proto/duq/ui/v1/ui.proto`, `internal/ui`, `proto/duq/node/v1/node.proto`, and `proto/duq/nest/v1/nest.proto` with `ScreenWindows`, `ScreenSnapshot`, and `ScreenAct`, regenerate `internal/gen`, and implement 3-method `nodes.Screen` and `nest.Screen` (with `cua/desktop` imported solely by `pkg/node/local` and `internal/nest/host` per `only-cua` `depguard`), verifying `Pipeline: Screen RPCs round-trip over node and nest tunnels and report headless hosts honestly` and `Pipeline: Nest link and daemon serve ScreenWindows, ScreenSnapshot, and ScreenAct` pass
- [x] 2.2 Add library-agnostic `ActStep`/`ActTarget`/`"stop_act"` support in `internal/node/host/hud.go` and `ui/`, and adapt them to `cua.Hooks{OnStep, ShouldInterrupt}` + pointer drift inside `pkg/node/local`, verifying `Pipeline: Duck HUD broadcasts step highlights and halts ScreenAct on human takeover signal` passes
- [x] 2.3 Add `screen_windows`, `screen_snapshot`, and `screen_act` (`Consequences: false`, zero `cua` imports) to `internal/ui/tools`, wire in `cmd/duq` and `cmd/duq-node`, update `.golangci.yaml`, `AGENTS.md`, and `docs/capabilities.md`, and verify `golangci-lint run`, `openspec validate --all --strict`, and `go test -short -race -count=1 ./...` pass

## Production verification

- [ ] Deploy to production, upgrade paired desktop nodes (`laptop` and `pc`), verify `screen_windows`, `screen_snapshot` (`@e1..@eN` + `vision=true` Set-of-Marks), `screen_act` batch execution with Duck HUD visual guidance, and instant physical mouse takeover (`interrupted=true`) on live hardware (`A-13`), and archive the `device-actions` OpenSpec change

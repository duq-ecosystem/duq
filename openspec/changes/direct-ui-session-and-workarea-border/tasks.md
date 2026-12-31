## 1. Wire Contract & RAII UI Session Lifecycle

- [x] 1.1 Add additive `end_session` field to `BrowserTabsRequest` and `ScreenWindowsRequest` in `proto/duq/ui/v1/ui.proto`, regenerate `internal/gen/duq/ui/v1`, and map `EndSession` in `internal/ui` and `internal/ui/wire`.
- [x] 1.2 Start `HudServer.TouchActSession` at `t=0ms` in `pkg/node/local.Screen.ScreenWindows` and `pkg/node/local.Browser.BrowserTabs(TabsList)`, handle `EndSession: true` without opening drivers, allow `HudServer.EndActSession` to conclude any held working UI session cleanly, and dispatch `EndSession: true` from `taskRunner.finalize` on `ui_task` completion.

## 2. Single-Call Orchestrator Contract, Cold-Start AT-SPI2 Readiness & Linux Workarea Border

- [x] 2.1 Update `UITaskTool`, `node_exec`, `bash`, and `internal/persona/agent.md` (`<= 3600 B`) so `models.Default` delegates browser/desktop goals directly to `ui_task` in a single call with a 1-sentence goal (without `node_exec`/`bash` wrappers), and retry empty cold-start AT-SPI2 window snapshots in `host_exec(background=true)`.
- [x] 2.2 Frame Linux `6px` amber screen borders around GDK monitor `workarea` without stealing X11 focus when `acting` toggles on an expanded `Duq HUD` (`internal/node/voice/desktop_linux.go`), and surface immediate `Thinking` badge/subtitle on open text turns in `internal/node/host/ui/app.js`.

## 3. Verification

- [x] 3.1 Run `openspec validate --all --strict`, `go test ./test/specs/...`, full `-race` tests, and Linux/Windows `golangci-lint` (`0 issues`).

## Production verification

- [ ] 4.1 Deploy to production (`<= 3m00s`) and run all 5 end-to-end desktop, browser, cross-domain, keep-open, and mouse soft-pause/takeover scenarios live against `duqcore` + `laptop` (`:0`), verifying speed, workarea border lifecycle, zero `node_exec` detours, and zero leftover windows/tabs.

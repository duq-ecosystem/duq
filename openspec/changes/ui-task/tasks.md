# Tasks: ui-task

## 1. Sliding-Window `ui_task` Executor in `internal/ui/tools` and `cmd/duq` Wiring

- [x] 1.1 Extend `uitools.Config` with `CheapEngine` and `CheapFits`, implement `UITaskTool` (`ui_task`, `Consequences: false`) in `internal/ui/tools/task.go` over existing `BrowserTools` and `ScreenTools` (target pinning, 3-call chunks with sliding 2-snapshot window, `CheapFits` trimming, `400` vision-to-text fallback, `interrupted=true` takeover stop, and `NEEDS_OWNER` escalation), and update `.golangci.yaml` (`ui-tools` `depguard`)
- [x] 1.2 Wire `cheapEng` and `cfg.fits[models.Cheap]` into `appendUITools` in `cmd/duq/core.go`, update `AGENTS.md`, and verify `Pipeline: ui_task executes multi-chunk browser workflows, pins target, and falls back to text-only on vision rejection` and `Pipeline: ui_task halts desktop execution immediately on human takeover or owner gate` pass with `golangci-lint run ./...`, `openspec validate --all --strict`, and `go test -short -race -count=1 ./...`

## Production verification

- [ ] Deploy to production in `<3m`, run end-to-end multi-step `ui_task` verification across headless browser (`nest`), paired node browser/desktop (`laptop` `:0` X11 + `AT-SPI2` + Duck HUD `stop_act` takeover + vision-rejection fallback), and archive the `ui-task` OpenSpec change

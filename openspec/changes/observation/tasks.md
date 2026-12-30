# Tasks: observation

- [x] Implement rolling-window exponential `FailureAlert` observer (`DefaultFailureWarnWindow = 15m`, `DefaultToolFailureThreshold = 3`, `FailureAlertFunc`, `SetFailureAlert`, `Config.OnFailureAlert`, `duq.failure_alerts`, `FormatNotice`) and cancellation/observation-turn loop suppression in `internal/telemetry` via TDD (`-race`, zero `time.Sleep`)
- [x] Document `[observation: ...]` under `# Protocol` in `internal/persona/agent.md` within `persona.MaxAgentBytes = 3600` with unit tests
- [x] Wire `s.telemetry.SetFailureAlert(s.notifyFailureAlert)` -> `s.agent.Notify` in `cmd/duq/core.go` with unit tests and mark `observation` as `done` in `docs/capabilities.md`
- [x] Pass `openspec validate --all --strict`, `go test -short -race -count=1 ./...`, and `golangci-lint run`, then open PR (commit type `improve`, CI/CD `<= 3m` with `Before` / `After` stated) and merge to `master`

## Production verification

- [ ] Verify `release` deployment on `master` (`<= 3m`, live production health and `observation` behaviour per `A-13`), archive `openspec/changes/observation/` in a follow-up PR, and move `DUQ-26` to `in_review` (`waiting_on="owner"`)

# Tasks: Shared Node Core Library and On-Demand Call Voice Mode

## Implementation
- [x] Extract `pkg/node` from `internal/node` + `pkg/nodemobile` invite/claim helpers without `os`, `os/exec`, `net`, `net/http`, or `syscall`
- [x] Implement on-demand call lifecycle (`Wake == nil`) in `pkg/node` voice session with `Voice.OnActive` and `HudSnapshot.CallActive`
- [x] Create `pkg/node/local` exposing `ClientCredentials`, `NewFiles`, and `NewActions`
- [x] Switch `cmd/duq-node` and `internal/node/voice` to `pkg/node` and remove `internal/node/*.go` and `pkg/nodemobile`
- [x] Update `.golangci.yaml`, `.github/workflows/ci.yaml`, `docs/architecture.md`, and `AGENTS.md`
- [x] Pass `golangci-lint`, `openspec validate --all --strict`, and `go test -race`

## Production verification
- [ ] Merge PR with green CI (<3m) and SonarQube Cloud, verify desktop nodes `laptop` and `pc` online, and archive change

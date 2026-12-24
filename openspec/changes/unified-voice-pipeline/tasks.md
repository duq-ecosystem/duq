# Tasks: Unified Voice Pipeline

- [x] Author OpenSpec change `unified-voice-pipeline` (proposal, design, tasks, 7 spec deltas)
- [x] Remove `internal/channel/voice` and `internal/voice/acpserver`, add migration `0014_drop_voice_channel.sql`, clean up `registry`, `client_status`, `deploy/`, `docs/architecture.md`, `AGENTS.md`
- [x] Implement `internal/channel/node` (`node.go`, `node_test.go`)
- [x] Update `internal/agent` (`intake.go`, `context.go`, `system.md`, `events.go`, `ledger.go`, `agent.go`, `turns.go`, tests)
- [x] Implement `internal/voice/brain` (`brain.go`, `brain_test.go`)
- [x] Upgrade `internal/speech/speech.go` and `internal/speech/tools` (`tools.go`, `tools_test.go`)
- [x] Wire `cmd/duq/core.go` and update `.golangci.yaml`
- [x] Fold `duq-voice` into `voice/` inside `duq`, bundle in `Dockerfile`, run `voice` service on `${DUQ_IMAGE:?}` in `deploy/compose.yaml`, and add `voice` CI job + cache in `.github/workflows/ci.yaml`
- [x] Add/update comprehensive tests (`node_test.go`, `brain_test.go`, `voice_test.go`, `tools_test.go`, `voice/tests/`)
- [x] Run `buf lint`, `buf breaking`, `golangci-lint`, `govulncheck`, builds, `go test -race`, `openspec validate --all --strict`
- [x] Commit on `unified-voice` branch (without pushing)

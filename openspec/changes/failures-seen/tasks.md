# Tasks: failures-seen

- [x] Create OpenSpec change `failures-seen` and validate with `openspec validate --all --strict`
- [x] Add `channel.Recovery` to `internal/channel`, implement in `channeltest` and `telegram`, and verify contract tests
- [x] Implement `fault.noted`, `state.fault`, `wakeForFailure`, and `ledger.answers` in `internal/agent/{events,ledger,turns,agent}.go`
- [x] Update `internal/agent/{command,approval,intake}.go` and `system.md`, and add `internal/agent/calls.go`
- [x] Update existing tests and add pipeline scenario tests covering all 17 pipeline scenarios in `internal/agent` and `internal/channel`
- [x] Run `go test -short -race -count=1 ./...`, `golangci-lint run`, and verify `internal/agent` coverage >= baseline

## Production verification

- [x] A card the owner deleted is closed by the next message
- [ ] A restart in the middle of a command logs no error

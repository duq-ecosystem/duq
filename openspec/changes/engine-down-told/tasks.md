# Tasks: engine-down-told

- [x] Create OpenSpec change `engine-down-told` and validate with `openspec validate --all --strict`
- [x] Add `Waiting func()` to `engine.Request` and health-wait step to `remote.Client` with `bufconn` + `synctest` tests
- [x] Add `engine.awaited`, `Parts.EngineDown`, and `notifyEngineDown` in `internal/agent` with tests
- [x] Wire `DUQ_ENGINE_DOWN_AFTER=30` in `deploy/.env.example`, `deploy/compose.yaml`, and `cmd/duq`
- [x] Run `go test -short -race -count=1 ./...`, `golangci-lint run`, and verify `internal/agent` coverage >= 96.0%

## Production verification

- [ ] A deployment during a turn does not fail it
- [ ] A message sent while the runtime's service is stopped is answered when it starts

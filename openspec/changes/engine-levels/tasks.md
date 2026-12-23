## 1. Proto and Engine Adapter Config

- [x] 1.1 Add `string level = 6;` to `RunStart` in `proto/duq/engine/v2/engine.proto` and run `buf generate`
- [x] 1.2 Add `Slot string` to `internal/engine/adapter.Config`

## 2. Per-Slot Isolation and Remote Multiplexing

- [x] 2.1 Update `internal/engine/antigravity` to isolate `.gemini/config/agents/<agentName>.md` and `--agent` by `Slot` with unit test
- [x] 2.2 Update `internal/engine/claude` to isolate `mcp-<Slot>.json` by `Slot` with unit test
- [x] 2.3 Implement `remote.NewLevelsServer` and `remote.NewLevelClient` in `internal/engine/remote` with concurrent `default` + `cheap` `bufconn` test

## 3. Composition Root and Docs

- [x] 3.1 Update `cmd/duq/engine.go` and `cmd/duq/core.go` to wire `map[models.Level]engine.Engine` and `map[models.Level]func(engine.Request) bool`
- [x] 3.2 Update `docs/architecture.md` (`A-22`), `docs/capabilities.md`, and run `go test -race ./...`, `golangci-lint run`, `openspec validate --all --strict`

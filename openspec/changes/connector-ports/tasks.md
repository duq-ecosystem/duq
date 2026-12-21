## 1. The ports

- [x] 1.1 The test of the scenario `Pipeline: A kept sign-in keeps its form`, green on the code as it is (D-2)
- [x] 1.2 `ports.go`: the two ports and the moved values; `NewManager` takes them (D-1)
- [x] 1.3 The kept sign-in as an opaque JSON object (D-2)
- [ ] 1.4 The two clients import the connectors; the import rules of `.golangci.yaml`; `cmd/duq/core.go` (D-3)
- [x] 1.5 The tests name the moved types (D-4)

## 2. The rules

- [ ] 2.1 The rows of `AGENTS.md` of `internal/connectors`, `internal/connectors/mcp`, `internal/connectors/registry` and `cmd/duq`
- [ ] 2.2 Build, linter, unit tests, integration tests, `openspec validate --all --strict`

## 3. Production

- [ ] 3.1 Deploy and verify on the production installation the scenario `The owner uses a connected server and the catalogue as before`

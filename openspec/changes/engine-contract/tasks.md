## 1. The contract

- [x] 1.1 The test of `Pipeline: A reply has its parts in the port's order` for each adapter; `engine.Message` with the tool parts (D-1)
- [ ] 1.2 The test of `Pipeline: Every error of the port crosses the engine service`; the two kinds in `proto/`, `buf generate`, `kinds()` (D-2)
- [x] 1.3 The test of `Pipeline: A tool call with no tool offered ends the call`; `runToolCall`; the native error of an unread body (D-8)

## 2. The port without logic

- [ ] 2.1 `internal/engine/process`: `Timed`, `Start`, `Process`; the two CLI adapters on it; `WritePrivate` removed (D-3)
- [ ] 2.2 `engine.Config.Path` filled by `cmd/duq`; no `os.Getenv` under `internal/engine` (D-4)
- [ ] 2.3 `Offer.Authorization` (D-5); `engine.Summary`, `tools.Arguments` (D-6); `Bridge.Err` unexported (D-9)
- [ ] 2.4 The two CLI engines compared; a shared run of three or more statements moved (D-7)

## 3. The rules

- [ ] 3.1 The import rules of `.golangci.yaml`; A-2 and A-3 of `docs/architecture.md`; the rows of `AGENTS.md`
- [ ] 3.2 Build, linter, unit tests, integration tests, `buf lint`, `openspec validate --all --strict`; the count of working code before and after

## 4. Production

- [ ] 4.1 Deploy and verify on the production installation the scenario `The owner talks to Duq on the engine of a vendor's CLI as before`

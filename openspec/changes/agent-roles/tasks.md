## 1. The parts

- [x] 1.1 `Parts.Tools` and `agent.Gate`, with the test of the scenario `Pipeline: The application is not built without the wrapping of a turn's tools`; `cmd/duq/core.go` and the import rule (D-2)
- [x] 1.2 The ledger (D-1.1)
- [x] 1.3 The intake and the greeter (D-1.2, D-1.5)
- [x] 1.4 The approvals (D-1.3)
- [x] 1.5 The turns and `Agent` (D-1.4, D-1.6)

## 2. The tables

- [ ] 2.1 What precedes a step by the kind of the input (D-3.1)
- [ ] 2.2 The fold of an event of a turn by its type (D-3.2)

## 3. The rules

- [ ] 3.1 The rows of `AGENTS.md` of `internal/agent`, `internal/discovery`, `internal/approval` and `cmd/duq`
- [ ] 3.2 Build, linter, unit tests, integration tests, `openspec validate --all --strict`

## 4. Production

- [ ] 4.1 Deploy and verify on the production installation the scenario `The owner talks to Duq, approves an action and runs a command as before`

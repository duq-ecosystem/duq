## 1. The gate and the parts of the agent

- [x] 1.1 `approval.NewGate` takes a provider always: remove the three `inner == nil` branches; the tests give an empty `toolstest.Memory`
- [x] 1.2 `agent.Parts` and `agent.New(Parts) (*Agent, error)` with the checks of D-3; tests of the two `Pipeline:` scenarios of the second requirement and of the default channel

## 2. The commands

- [x] 2.1 The port `internal/command` of D-1
- [x] 2.2 The agent runs the commands it is given (messages and presses), with the three `Pipeline:` scenarios of the first requirement; `accept` names no command
- [x] 2.3 `internal/command/enginecommand`: the engine command moved, its tests moved with it; `internal/agent/engine.go` removed
- [x] 2.4 `connectors.Manager.Commands()`; `agent.Connectors`, `isConnectorCommand` and `answerConnectors` removed
- [x] 2.5 `cmd/duq` builds the agent from `agent.Parts` with the commands

## 3. The engine adapters

- [x] 3.1 `internal/engine/transcript`: `Prompt` and its helpers moved with their tests
- [x] 3.2 `mcpbridge.Bridge.Offer` with its test; the two adapters create the bridge in `New` and use `Offer`

## 4. What leaves `cmd/duq`

- [ ] 4.1 `internal/credentials/store`
- [ ] 4.2 `internal/api`: the middleware and the three handlers, their tests moved

## 5. The rules

- [ ] 5.1 `docs/architecture.md` `A-2`, `A-3`; the depguard rules of `.golangci.yaml`; the rows of `AGENTS.md`
- [ ] 5.2 Build, linter, unit tests, integration tests, `govulncheck`, `openspec validate --all --strict`

## 6. Production

- [ ] 6.1 Deploy and verify on the production installation the scenarios `The owner switches the engine as before` and `The owner lists the connectors as before`, and the scenarios of `engine-command` and `channel-choice` again

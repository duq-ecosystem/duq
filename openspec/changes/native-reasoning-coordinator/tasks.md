## 1. Native Reasoning Stream & Effort Support

- [x] 1.1 Support optional per-model/level `reasoning` effort (`low`, `medium`, `high`) in `internal/models` (`Table.Effort` / `Table.Check`), wire `adapter.Config.ReasoningEffort` in `cmd/duq/engine.go`, and send `reasoning_effort` (`omitempty`) in `internal/engine/native`.
- [x] 1.2 Accept incoming `delta.reasoning` chunks alongside `delta.reasoning_content` in `internal/engine/native`, streaming thinking to `Request.Watch` and replaying it across tool rounds.

## 2. Coordinator A2A Delegation Behavioural Gate

- [x] 2.1 Add `CaseCoordinatorDelegation` (`coordinator-a2a-delegation`) to `internal/evals` and `internal/evals/baseline.json`, and verify `go test -race`, `golangci-lint`, and `openspec validate --all --strict`.

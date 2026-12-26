## 1. Pre-conversation owner language precedence (`internal/persona`, `internal/agent`, `internal/voice/brain`)

- [x] 1.1 Update `internal/persona/core.md` and `internal/persona/talker.md`, `internal/agent` (`events.go`, `context.go`, `persona_test.go`), and `internal/voice/brain` (`brain.go`, `brain_test.go`) so `[owner language: <tag>]` is emitted only before any owner message, talk turn, or compacted summary exists in the conversation, keeping `Compiled.Agent <= 3600` B and `Compiled.Talker <= 1200` B

## 2. Behavioral evaluation suite and drift baseline (`internal/evals`)

- [x] 2.1 Create `internal/evals` (`evals.go`, `cases.go`, `harness.go`, `baseline.json`, `evals_test.go`) implementing the 7 multi-turn behavioral cases, drift calculation, `DefaultBaseline`, `Compare` release gate, and text/JSON formatting, with strict `depguard` rules in `.golangci.yaml`

## 3. CLI runner `duq eval`, pipeline release gate, and documentation (`cmd/duq`, `.github/workflows/ci.yaml`, `docs/`)

- [x] 3.1 Add `programs.Eval` (`"eval"`), `cmd/duq/eval.go` (`duq eval [--json]` supporting both in-core execution and host-directory `Stack.InCore` delegation), and unit tests in `cmd/duq`
- [x] 3.2 Add the pre-`Release` `Evaluate` gate in `.github/workflows/ci.yaml`, update `docs/capabilities.md` (`evals` status `done`), `docs/architecture.md`, and `AGENTS.md`, and verify `openspec validate --all --strict`, `go test -race -count=1 ./...`, and `golangci-lint run`

## Production verification

- [ ] Verify PR CI finishes under three minutes with all checks, `mutation-diff`, and SonarQube Cloud green, merges to `master`, deploys to production, and passes live `/opt/duq/duq eval` execution on the production server against real models within `baseline.json` before archiving `evals`

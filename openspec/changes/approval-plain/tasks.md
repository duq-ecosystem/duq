## 1. Code

- [x] 1.1 `Gate.ForTurn(func(Pending))`; `Recorder` and `Pending.ID` gone
- [x] 1.2 `turns.answer` appends to its own list; `requestEvents` names the approvals; `turnRecorder` and `ids` gone
- [x] 1.3 The tests of the gate and of the discovery give a function; the repeating test of the gate is its row
- [x] 1.4 The row of `internal/approval` in `AGENTS.md`
- [x] 1.5 Build, linter, unit tests, `govulncheck`, `openspec validate`

## 2. Verification

- [ ] 2.1 `Pipeline: A call with consequences is recorded frozen and its provider is not called`
- [ ] 2.2 `Pipeline: The approvals of a step are named by the turn and their order`
- [ ] 2.3 `Pipeline: The import rules of the gate hold`
- [ ] 2.4 `The owner approves a call after the gate is given as itself`, on the production installation

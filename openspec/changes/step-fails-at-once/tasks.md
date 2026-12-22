Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The frame

- [x] 1.1 `Pipeline: A tool that fails in the core fails its step at once`: the test of the bridge fails (the call
  returns a tool result, nothing is failed, the parts hold the call); D-1: `Offer` takes `fail`, `call` fails the
  step, `Taken` returns the parts, `Run` gives the step its context
- [x] 1.2 `Pipeline: A step that fails within its time stops what it left running`: the test of `Timed` fails (the
  stop is not called); D-2: `Timed` calls `stop` for every failed step
- [x] 1.3 `Pipeline: A tool that fails in the core ends the step of a runtime at once`: the test of `Kept`, with
  `processtest.Bridge.Call`
- [x] 1.4 The doubles of the adapters' tests: the played Claude CLI writes nothing after a failed call; the ACP
  agent of the tests takes `session/cancel`
- [x] 1.5 Refactoring, the tests green: the stops of `claude.Engine.result` and `antigravity.Engine.Step` go (D-2);
  `toolPrefix` moves to the Claude adapter (D-3)
- [x] 1.6 `Pipeline: A late error of a tool does not fail the next step`, `Pipeline: A tool called outside a step is
  refused` and the suite of the engine port stay green (regression tests)

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`

## 3. Production and the archive

- [ ] 3.1 Deploy, and verify on the production installation: `The owner is answered on a subscription runtime as
  before`, on Claude and on Antigravity
- [ ] 3.2 Archive the change: `openspec-archive-change`

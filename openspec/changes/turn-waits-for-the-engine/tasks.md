Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The step

- [x] 1.1 `Pipeline: A step cut by the stop of the engine's service is taken again`: the test of the agent fails
  (the owner is sent `Turn failed`); D-2: `step` appends nothing, `ledger.start` ends the session of a turn taken
  again, the line of `ledger.load` goes
- [x] 1.2 `Pipeline: A step waits until the engine's service serves`: the test of the client fails (`the engine is
  not reachable.` after a refused connection); D-1: the call option
- [x] 1.3 `Pipeline: The stop of the engine's service during a step cuts the step` and `Pipeline: An interrupted
  turn is given to the engine again without a session` stay green (regression tests)

## 2. Checks

- [x] 2.1 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [x] 3.1 Deploy, and verify on the production installation: `A deployment during a turn does not fail it`
- [ ] 3.1.1 Left of 3.1: `A message sent while the runtime's service is stopped is answered when it starts`
- [ ] 3.2 Archive the change: `openspec-archive-change`

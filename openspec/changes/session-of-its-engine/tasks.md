Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The session of its engine

- [x] 1.1 `Pipeline: A session another engine issued is not named`: the test fails (the call names `s1`);
  `repliedData.Engine`, `Parts.EngineName`, `state.reply`, `state.replied`, `cmd/duq`
- [x] 1.2 `Pipeline: A session recorded without its engine is not named`: the journal of an earlier version
- [x] 1.3 `Pipeline: An agent without the name of its engine is refused`
- [x] 1.4 The tests of the sessions kept (a start on a finished turn whose answer was not sent, the notices given in
  the latest session) stay green with journals that record the engine of the tests

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`

## 3. Production and the archive

- [x] 3.1 Deploy, and verify on the production installation: `The first answer after a switch of the engine starts
  a session of the new engine`, `A turn is stored as five events`
- [ ] 3.2 Archive the change: `openspec-archive-change`

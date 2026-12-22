No task is begun before the project owner answers the open question of the proposal.

Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The one lookup

- [ ] 1.1 `Pipeline: The lookup of an unknown engine names the engines there are`: a test of
  `internal/engine/adapter` fails (no `Named`); D-1: `adapter.Named`
- [ ] 1.2 `Pipeline: An unknown engine is refused by name`: the test of the core started with `DUQ_ENGINE=nothing`
  wants the one text and fails with the registry's; `registry.Get` calls `adapter.Named`
- [ ] 1.3 `Pipeline: The sign-in refuses an unknown engine`: `TestTheSignInOfAnUnknownEngineIsRefused` takes the one
  text
- [ ] 1.4 `Login status reports an error`: `TestTheLoginStatusOfAnUnknownEngineIsAnError` takes the one text
- [ ] 1.5 `Pipeline: An unknown engine is refused with the names of the engines` stays green (a regression test)
- [ ] 1.6 Refactor with the tests green: `install.engineAdapter` is deleted, its three callers call `adapter.Named`

## 2. Checks

- [ ] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [ ] 3.1 Deploy, and verify on the production installation: `Login status reports an error`
- [ ] 3.2 Archive the change: `openspec-archive-change`

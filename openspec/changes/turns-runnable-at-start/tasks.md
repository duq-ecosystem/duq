## 1. The start refuses what the core cannot run

- [x] 1.1 `Pipeline: An open turn of a channel the core does not run stops the start`: the test fails, `Start`
  returning nil; `ledger.load` gives every open turn to `Agent.runnable`
- [x] 1.2 `Pipeline: A cut command the core no longer has stops the start`: the test fails, `Start` returning nil;
  `runnable` asks for the command of a turn of a command
- [x] 1.3 The lookups with an error in `turns.deliverAnswer` and `turns.command` are deleted

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

The change adds no behaviour: the tests of `internal/agent` pass before and after each task, unchanged.

## 1. One of each

- [x] 1.1 `turns.command` in place of `commands.run`; the type `commands` is deleted
- [x] 1.2 `turns.step` appends the `turn.finished` of a failed turn; `ledger.fail` is deleted
- [x] 1.3 `place.input`: `greet` and `Notify` put the core's own input it returns

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

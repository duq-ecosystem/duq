## 1. The greeting asks the fold

- [x] 1.1 `Pipeline: A start on a greeted version asks the journal for nothing`: the test fails, the journal being
  asked for one append and the notes being read; the fold keeps the greeted versions, and `greet` returns for one
  of them

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production

- [ ] 3.1 On the production installation: after a restart of the core's container on the same version, the next
  row of the table `events` has the `seq` that follows the last one before the restart

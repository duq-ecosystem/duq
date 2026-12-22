## 1. The table

- [x] 1.1 `Pipeline: A command that waits for the owner and fails after a signal ends as an interrupt`: the test
  fails for `deploy`, `switch` and `install`, which end with their own error; D-1: `forOwner` in the table, the
  wraps of the commands go
- [x] 1.2 Refactoring, the tests green: `host` takes the input (D-2)

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`

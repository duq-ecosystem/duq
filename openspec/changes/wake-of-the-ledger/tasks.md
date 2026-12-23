## 1. The runner waits through the ledger

- [x] 1.1 `ledger.await` holds the wait for a wake-up and the read that follows it; `(*Agent).run` calls it and reads
  no field of the ledger; the tests of `internal/agent`, which all pass through the runner, stay green

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

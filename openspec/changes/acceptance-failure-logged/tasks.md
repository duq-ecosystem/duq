## 1. The failure of an acceptance

- [x] 1.1 `Pipeline: A node that fails the acceptance is logged and its tunnel is closed`: a test with a node whose
  `Accepted` fails, seen to wait for a record that never comes
- [x] 1.2 `link.New` takes the log, and `accept` logs `node not accepted` with `node` and `error` before it closes
  the tunnel; `cmd/duq/core.go` and the test of `internal/node` give it a log

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`

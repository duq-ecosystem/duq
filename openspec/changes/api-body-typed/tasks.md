## 1. The body has its types

- [x] 1.1 `writeJSON` takes `healthBody`, `nodeInfo` or `errorBody`; the tests of `internal/api` stay green

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

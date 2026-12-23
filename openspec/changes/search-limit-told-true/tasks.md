## 1. The file says what the core does

- [x] 1.1 The comment of `DUQ_CONNECTORS_SEARCH_LIMIT` in `deploy/.env.example`

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

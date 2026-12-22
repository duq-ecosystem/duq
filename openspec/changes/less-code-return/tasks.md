The tests are the ones that already pass, green before and after each step.

## 1. The code

- [x] 1.1 D-1, D-4: `cmd/duq/core.go`
- [x] 1.2 D-2: `internal/install`
- [x] 1.3 D-3: `internal/api`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`

The tests are the ones that already pass, green before and after each step.

## 1. The code

- [x] 1.1 D-1, D-2, D-3: `internal/connectors/manager`
- [x] 1.2 D-4: `connectorstest.Grants`, used by the tests of `internal/connectors/mcp`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, `openspec validate --all --strict`

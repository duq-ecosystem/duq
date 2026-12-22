The tests are the ones that already pass, green before and after each step.

## 1. The code

- [x] 1.1 D-1: `internal/install/screen/plain.go`; the test of the removed path is removed
- [x] 1.2 D-2: `internal/engine/mcpbridge/bridge.go`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`

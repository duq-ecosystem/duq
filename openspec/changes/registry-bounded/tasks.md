## 1. The registry's answer is bounded

- [x] 1.1 Test `Pipeline: An answer of the registry past the bound fails the request`, seen failing: the search and
  the lookup returned the entry of a body longer than the bound
- [x] 1.2 D-1, D-2: the bound in `registry.New` and `get`, passed by `cmd/duq`
- [x] 1.3 The comment of `DUQ_CONNECTORS_BODY_LIMIT` in `deploy/.env.example`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`

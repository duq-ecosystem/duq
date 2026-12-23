## 1. Specification & Documentation
- [x] 1.1 Create OpenSpec change `isolated-agents` and validate with `openspec validate --all --strict`.
- [ ] 1.2 Update `docs/architecture.md` and `AGENTS.md` with the isolated-agents boundary and packages.

## 2. Secrets & Database
- [ ] 2.1 Add `secrets.IsolatedKey` and `secrets.IsolatedProvider` in `internal/secrets/secrets.go` with unit tests.
- [ ] 2.2 Add `internal/migrations/0012_isolated.sql` with `isolated_sessions`, `isolated_idempotency`, and `isolated_usage`.

## 3. Core Isolated Package & Adapters
- [ ] 3.1 Implement `internal/isolated` (types, ports, tool capture provider, service, and unit tests).
- [ ] 3.2 Implement `internal/isolated/postgres` (session, idempotency, and usage stores) and integration test in `test/integration/isolated_test.go`.
- [ ] 3.3 Implement `internal/isolated/httpapi` (HTTP routes, Bearer auth, body limit, `X-Request-Id`, error mapping, and unit tests).

## 4. Composition Root, Configuration & Linter
- [ ] 4.1 Wire `DUQ_ISOLATED_AGENTS`, `duq isolated key|provider`, and `clientMux` mounting in `cmd/duq` and `deploy/.env.example` / `deploy/compose.yaml`.
- [ ] 4.2 Add `depguard` rules in `.golangci.yaml` and verify `golangci-lint run` and `go test -race`.
- [ ] 4.3 Deploy to production, verify live endpoints, and archive `isolated-agents`.

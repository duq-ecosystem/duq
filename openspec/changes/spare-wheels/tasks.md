## 1. The places

- [x] 1.1 The test of `The managing tools and the tools of the discovery are listed with their schemas as before`
  against today's schemas (behaviour that already works: it passes at once); D-1, D-3
- [x] 1.2 The test of `A managing tool called with arguments that are not JSON says so`; D-2: no dropped error, the
  constructors of the manager's provider and of the discovery return the error, `cmd/duq` ends with it at start
- [x] 1.3 The test of `A handler flushes through the identifier of its request`; D-4
- [x] 1.4 D-5
- [x] 1.5 Build, vet, linter, unit tests, govulncheck, `openspec validate --all --strict`; the count of working code
  and of `nolint` before and after

## 2. Production

- [ ] 2.1 Deploy and verify `The model connects and manages a server after the deployment` on the production
  installation

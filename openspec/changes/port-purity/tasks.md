## 1. The ports

- [x] 1.1 `internal/engine/adapter` (D-1)
- [x] 1.2 `internal/channel/adapter` (D-2)
- [x] 1.3 The test of `Pipeline: The summary block is in the request`; D-3

## 2. The rules

- [x] 2.1 `.golangci.yaml` (D-4); see the linter refuse a forbidden import written on purpose, then remove it
- [x] 2.2 `docs/architecture.md`, `AGENTS.md` (D-5)
- [x] 2.3 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the count of working code before and after

## 3. Production

- [ ] 3.1 Deploy and verify on the production installation the scenario `The owner is answered and offered the engines after the ports are narrowed`

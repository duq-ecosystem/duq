## 1. The program

- [x] 1.1 `internal/child` out of `internal/engine/process`, with its tests
- [x] 1.2 `proto/duq/packages/v1`, `internal/connectors/packages`: the client and the server (the scenarios of "The
      service runs a package as one process" and of "A package server lives as long as its session")
- [x] 1.3 `cmd/duq`: the command `packages` and its health check, the variables

## 2. The connectors

- [x] 2.1 `internal/connectors`: `Package`, `Stdio`, the port `Packages`; the registry's client and its double
- [x] 2.2 The migration, the store of Postgres and the one in memory, the contract
- [x] 2.3 `internal/connectors/mcp`: the session of a package server
- [x] 2.4 `internal/connectors/manager`: the choice, the variables, the texts, the same server

## 3. The stack

- [x] 3.1 `Dockerfile`, `deploy/compose.yaml`, `deploy/.env.example`, `test/compose`

## 4. Documents

- [x] 4.1 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`, `.golangci.yaml`

## 5. Checks

- [x] 5.1 The build, the linter, every test, `openspec validate --all --strict`; the time of the pipeline before and
      after
- [ ] 5.2 After the deployment, every scenario without `Pipeline:` in the real Telegram

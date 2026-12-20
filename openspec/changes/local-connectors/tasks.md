## 1. The runner

- [ ] 1.1 `.github/workflows/environment.yaml`: ToolHive's image in the mirror; `deploy/compose.yaml`: the service
      `runner`, its network and volume (D-1); `deploy/.env.example`: `DUQ_RUNNER_URL`,
      `DUQ_CONNECTORS_START_TIMEOUT`
- [ ] 1.2 `connectors.Runner` and its in-memory implementation in `connectorstest`; `internal/connectors/runner`,
      the client (D-2)

## 2. The packages

- [ ] 2.1 `registry`: the package of an entry (scenarios "The first package Duq can run is chosen", "A package Duq
      cannot run is not offered", "A server with an address is connected by its address")
- [ ] 2.2 `Connector.Package`, `Connector.Env`: the store in memory, the contract suite, the migration, the adapter
      of Postgres
- [ ] 2.3 `Manager`: the workload of each type, the variables and their questions, the wait, the address
      (scenarios of the second and the fourth requirement)
- [ ] 2.4 `Provider`: the status, the restart and the re-creation before a session (scenarios of the third
      requirement); `Manager.Remove` (scenario "Removing deletes the workload")
- [ ] 2.5 The search line and `/connectors` (scenario "The search names the package"); `cmd/duq`: the runner's
      client given to the manager

## 3. The stack

- [ ] 3.1 `test/compose`: scenarios "The runner of the stack runs a package" and "The restart of the runner is
      survived"

## 4. Documents

- [ ] 4.1 `docs/architecture.md` (the runner, `A-24`), `AGENTS.md`, `README.md`

## 5. Checks

- [ ] 5.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `go test -race -count=1 -p 1 ./...`,
      `openspec validate --all --strict`
- [ ] 5.2 After the deployment, every scenario without `Pipeline:` in the real Telegram on `antigravity`, `claude`
      and `native`

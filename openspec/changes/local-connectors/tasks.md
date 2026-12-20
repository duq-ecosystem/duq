## 1. The image

- [ ] 1.1 `.github/workflows/environment.yaml`: the Node.js and uv images in the mirror; `Dockerfile`: the final
      stage (D-1); `deploy/compose.yaml`: the volume `connectors`; `deploy/.env.example`: `DUQ_CONNECTORS_DIR`,
      `DUQ_CONNECTORS_START_TIMEOUT`

## 2. The packages

- [ ] 2.1 `registry`: the package of an entry and its command (scenarios "The first package Duq can run is chosen",
      "A package Duq cannot run is not offered", "A server with an address is connected by its address", "The
      command of each package type")
- [ ] 2.2 `Connector.Package`, `Connector.Env`: the store in memory, the contract suite, the migration, the adapter
      of Postgres
- [ ] 2.3 `mcp.Client`: the kept session of a package server, its environment, its start and its end (scenarios of
      the second and the third requirement)
- [ ] 2.4 `Manager`: the variables and their questions, removing (scenarios of the fourth and the fifth
      requirement); the search line, the card (scenario "The card of a package server names what will run") and `/connectors`; `cmd/duq`

## 3. The stack

- [ ] 3.1 `test/compose`: scenario "The image runs both kinds of package"

## 4. Documents

- [ ] 4.1 `docs/architecture.md`, `AGENTS.md`, `README.md`

## 5. Checks

- [ ] 5.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `go test -race -count=1 -p 1 ./...`,
      `openspec validate --all --strict`
- [ ] 5.2 After the deployment, every scenario without `Pipeline:` in the real Telegram on `antigravity`, `claude`
      and `native`

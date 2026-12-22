## 1. The image

- [ ] 1.1 `Dockerfile`: the final stage and `uv` from the mirror copies (D-1); `deploy/compose.yaml`: the volume
      `connectors`; `deploy/.env.example`: `DUQ_CONNECTORS_DIR`, `DUQ_CONNECTORS_START_TIMEOUT`

## 2. The packages

- [ ] 2.1 `internal/connectors/registry`: every package of an entry (scenario "Pipeline: The client of the registry
      keeps the packages of an entry"); `internal/connectors/connectorstest`: the registry in memory holds packages
- [ ] 2.2 `connectors.Connector.Package`, `connectors.Connector.Env`, the transport `stdio`: the store in memory,
      the contract suite, the migration, the adapter of Postgres (scenarios "Pipeline: A package and its variables
      are kept", "Pipeline: The store of connectors keeps its contract on Postgres")
- [ ] 2.3 `internal/connectors/mcp`: the kept session of a package server, its environment, its start and its end
      (scenarios of the second and the third requirement of `local-connectors`)
- [ ] 2.4 `internal/connectors/manager`: the choice of a package and its command (scenarios "Pipeline: The first
      package Duq can run is chosen", "Pipeline: A package Duq cannot run is not offered", "Pipeline: A server with
      an address is connected by its address", "Pipeline: The command of each package type", and the modified
      scenarios of the search and of a connection that fails)
- [ ] 2.5 `internal/connectors/manager`: the variables and their questions, removing (scenarios of the fourth and
      the fifth requirement); the search line, the card ("Pipeline: The card of a package server names what will
      run") and the list ("Pipeline: The list names the package of a package server")
- [ ] 2.6 `cmd/duq`: the two variables (scenario "Pipeline: A wrong variable of the package servers stops the core")

## 3. The stack

- [ ] 3.1 `test/compose`: scenario "Pipeline: The image runs both kinds of package"

## 4. Documents

- [ ] 4.1 `docs/architecture.md`, `AGENTS.md`, `README.md`

## 5. Checks

- [ ] 5.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `go test -race -count=1 -v ./...`,
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 5.2 After the deployment, every scenario without `Pipeline:` in the real Telegram on `antigravity`, `claude`
      and `native`

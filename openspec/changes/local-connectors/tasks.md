## 1. The node

- [ ] 1.1 `proto/duq/node/v1/link.proto`: the frames of a program (D-1); `buf generate`
- [ ] 1.2 `internal/nodes`: `Program`, `Run`, `Forget`; `nodestest`: both in memory, in the contract suite
- [ ] 1.3 `internal/nodes/link`: `Run` and `Forget` over the stream (scenario "The input and the output pass the
      link")
- [ ] 1.4 `cmd/duq-node`: the arguments of `docker run` (scenarios "The command of a container", "A name that is not
      a connector's is refused"), the bounds from the environment, the handling of the frames
- [ ] 1.5 `cmd/duq-node`: `ProgramForget`, and the removal at the start (D-2)
- [ ] 1.6 `test/integration`: scenarios "The node runs a container", "A node that starts removes what an earlier one
      left"

## 2. The connectors

- [ ] 2.1 `internal/connectors/registry`: packages and variables (scenarios "The first package Duq can run is
      chosen", "A package Duq cannot run is not offered", "A server with an address is connected by its address")
- [ ] 2.2 `Connector.Package` and `Env`; the store in memory, its contract suite, `0003_connector_packages.sql` and
      the adapter of Postgres (scenario "A package and its variables are kept")
- [ ] 2.3 The program of a connector (scenarios "The program of each package type", "The variables of a program")
- [ ] 2.4 `mcp.Client`: the kept session of a program (scenarios "The calls of a server share one program", "A
      program that ended is started again")
- [ ] 2.5 `Manager`: connecting a package, the values by `/key`, the node that is not connected, removing (scenarios
      "A package waits for every value it requires", "A node that is not connected is told", "Removing asks the
      node to forget")
- [ ] 2.6 The lines of the search and of the list (D-6; scenario "The search names the package")

## 3. The programs and the stack

- [ ] 3.1 `cmd/duq`: the new variables, the manager given the nodes and `DUQ_NODE_NAME`, the sessions closed when
      the core stops
- [ ] 3.2 `deploy/.env.example`, `deploy/compose.yaml`; the copies of the `node` and `uv` images in
      `.github/workflows/environment.yaml`, named with their digests; the variables in `test/integration` and
      `test/compose`

## 4. Documents

- [ ] 4.1 `docs/architecture.md`, `AGENTS.md`, `README.md`

## 5. Checks

- [ ] 5.1 `go build ./...`, the linter, `buf lint`, `go test -short -race -count=1 ./...`,
      `go test -race -count=1 -p 1 ./test/integration/...`, `openspec validate --all --strict`
- [ ] 5.2 After the deployment: every scenario without `Pipeline:` in the real Telegram on `antigravity`, `claude`
      and `native`

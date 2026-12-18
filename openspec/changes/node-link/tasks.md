# Tasks

Every task that writes code goes by the cycle of `AGENTS.md`, one scenario at a time: one test, seen to fail for the
reason expected, then only the code that makes it pass. A task names its scenarios; it is done when its command is
green. The unit tests follow the rule of `test-pyramid`.

## 1. The core's side of the link

- [x] 1.1 `internal/nodes`, `internal/nodes/nodestest` (D-1) and `internal/nodes/link` (D-3), the service and a
      client joined by `bufconn`, the store on `secretstest`: every `Pipeline:` scenario of `A node connects to the
      core with its key` and of `The core reaches a node through one port`, one at a time. Verified by
      `go test ./internal/nodes/...`
- [x] 1.2 `GET /nodes/{name}` on the port (D-3), by `httptest.NewRecorder` on `nodestest`: every scenario of
      `The core looks up a connected node`; removal of the request and reply helpers of `internal/bus`. Verified by
      `go test ./cmd/duq/ ./internal/bus/`
- [x] 1.3 `duq node --name` (D-5), by the program's function on `secretstest`: the hash is kept and the key is not;
      a key of a wrong form is refused; an invalid name is refused; nothing is printed. Verified by
      `go test ./cmd/duq/`
- [x] 1.4 `cmd/duq`: the node listener serves the link (D-3): a missing `DUQ_NODES_ADDR` is named. Verified by
      `go test ./cmd/duq/`

## 2. The node

- [x] 2.1 `cmd/duq-node`, its client on `bufconn` (D-4): `ready` on `welcome`; the `info request` line and the
      reply; the exit on `Unauthenticated`; a new `Connect` after another end. Verified by `go test ./cmd/duq-node/`
- [x] 2.2 `cmd/duq-node`, by the function its `main` calls (D-4): a missing variable is named; a key of a wrong form
      is refused; the node reads no variable of the bus. Verified by `go test ./cmd/duq-node/`

- [x] 2.3 `cmd/duq-node` (D-4, D-6): the pause before a new `Connect`, on the fake clock of `testing/synctest`; the node
      name pattern is `nodes.NamePattern`, with the constant of `cmd/duq-node` removed. Verified by
      `go test ./cmd/duq-node/`

## 3. The stack and the installer

- [x] 3.1 `deploy/compose.yaml`, `deploy/.env.example` (D-3, D-5): a test of the embedded `compose.yaml`: NATS
      publishes no port; the node port is published on `127.0.0.1` only; the service `duq` names no
      `DUQ_NODE_KEY`. Verified by `go test ./deploy/`
- [x] 3.2 `internal/install` (D-5): the key is generated once and kept; `duq node --name` runs with the key on
      standard input before the stack starts. Verified by `go test ./internal/install/...`
- [x] 3.3 `.golangci.yaml` (D-6). Verified by `go tool -modfile=tools/deps/go.mod golangci-lint run`
- [x] 3.4 `test/compose`: the started stack publishes no port of a message broker. The core does not listen before
      Telegram accepts its token, which the pipeline does not have (`A-14`), so the node's connection to the core of
      a started stack is verified by 5.1. Verified by the pipeline's `go test ./test/compose/`
- [x] 3.5 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`. Verified by
      `openspec validate --all --strict` and by reading the table of `AGENTS.md` against the tree

## 4. Checks

- [ ] 4.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 4.2 Pull request, `ci` green on its head commit, merged by rebase

## 5. Production

- [ ] 5.1 `Deployment connects the node to the core`, observed on the production installation
- [ ] 5.2 `The bus has no port on the host`, `Nothing on the host puts an input into the inbox`, observed on the host
- [ ] 5.3 `The node comes back after the core restarts`, observed on the production installation
- [ ] 5.4 `A node with another key is refused`, observed on the production installation

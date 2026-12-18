## 1. Tests

Unit tests only, by the rule of `unit-tests`; each is written before its code and seen to fail.

- [ ] 1.1 `internal/gateway/nodes`, the service and a client joined by `bufconn`, the bus behind an interface of the
      test and the store on `secretstest`: every `Pipeline:` scenario of `The core reaches a node through the
      gateway` and of the refused streams (D-2)
- [ ] 1.2 `cmd/duq-node`, its client on `bufconn`: `ready` on `welcome`, the `info request` line and the reply, the
      exit on `Unauthenticated`, a new `Connect` after another end; by its function: a missing variable and a key of
      a wrong form (D-3)
- [ ] 1.3 `cmd/duq-gateway node`, by its function on `secretstest`: the hash is kept and the key is not; a key of a
      wrong form and an invalid name are refused; nothing is printed (D-4)
- [ ] 1.4 `internal/install`: the key is generated once and kept; `gateway node --name` runs with the key on standard
      input before the stack starts (D-4)
- [ ] 1.5 `deploy`: the embedded `compose.yaml` parsed: NATS publishes no port; the gateway's node port is published
      on `127.0.0.1` only; the service `gateway` names no `DUQ_NODE_KEY`

## 2. Code

- [ ] 2.1 `proto/duq/node/v1/link.proto`, generated code (D-1)
- [ ] 2.2 `internal/gateway/nodes` (D-2)
- [ ] 2.3 `cmd/duq-gateway`: the node listener and the command `node` (D-2, D-4)
- [ ] 2.4 `cmd/duq-node`: the stream in place of the bus (D-3)
- [ ] 2.5 `deploy/compose.yaml`, `deploy/.env.example`, `internal/install`, `.golangci.yaml` (D-2, D-4, D-5)
- [ ] 2.6 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`

## 3. Checks

- [ ] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 3.2 Pull request, `ci` green on its head commit, merged by rebase

## 4. Production

- [ ] 4.1 `Deployment connects the node through the gateway`
- [ ] 4.2 `The bus has no port on the host`
- [ ] 4.3 `The node comes back after the gateway restarts`
- [ ] 4.4 `A node with another key is refused`

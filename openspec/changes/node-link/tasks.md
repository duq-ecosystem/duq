## 1. Tests

- [ ] 1.1 `internal/gateway/nodes` over a real NATS and a real gRPC connection: a stream with the right key gets
      `welcome` and answers a bus request with the request's identifier; a wrong key, an unknown name and an invalid
      name end with `Unauthenticated`; with no stream the bus has no responder; a second stream of a name ends the
      first; a request waiting when the stream ends is answered with `Duq-Error: node disconnected`; a node's error
      result is answered with `Duq-Error` (D-2)
- [ ] 1.2 `test/e2e`, the real `duq-gateway` and `duq-node`: the node writes `ready` once the gateway listens, also
      when the gateway starts after it and when the gateway is restarted; a refused key ends the node with its line;
      the node rejects a missing variable and a key of a wrong form; `duq-gateway node` keeps the hash, refuses a
      value of a wrong form, and never prints the key (D-3, D-4)
- [ ] 1.3 The tests of `GET /nodes/{name}` pass unchanged, with the node connected through the gateway
- [ ] 1.4 `internal/install`: the key is generated once and kept; `gateway node --name` runs with the key on standard
      input before the stack starts (D-4)
- [ ] 1.5 `test/compose`: the only published ports are the core's HTTP port and the gateway's node port, both on
      `127.0.0.1`; the service `gateway` has no `DUQ_NODE_KEY`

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

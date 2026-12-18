## 1. Tests

- [ ] 1.1 `internal/engine/remote`: a `Step` through client and server returns the reply of the served engine, calls
      `Watch` in order, maps each named error so that `errors.Is` holds and the text is kept, maps another error to
      its text, and cancels the served call when the caller's context is cancelled; a call to an address nothing
      listens at fails at once (D-1)
- [ ] 1.2 `internal/engine/remote`: `Load`, `Save`, `Remove` through client and server act on the served
      credentials; `Load` of nothing reports that nothing is kept (D-1)
- [ ] 1.3 `internal/migrations`: a database at version 7 with a row of `credentials` has, after `Up`, the row
      `engine/<engine>` that opens to the same value, and no table `credentials` (D-7)
- [ ] 1.4 `internal/engine/antigravity`: the runtime's command has exactly the three variables (D-8)
- [ ] 1.5 `test/e2e`: `duq-engine` rejects an unknown argument, a missing variable, an adapter without a runtime;
      `duq-gateway login` refuses an adapter with a runtime; the core rejects a missing `DUQ_GATEWAY_ADDR` and starts
      without any `DUQ_ENGINE*`
- [ ] 1.6 `internal/install`: the status and the sign-in run in `gateway` for an adapter without a runtime and in
      `engine` for one with it; `COMPOSE_PROFILES` is `runtime` or empty by the adapter (D-4, D-6)
- [ ] 1.7 `test/compose`: with the profile the service `engine` is healthy, resolves `gateway`, and does not resolve
      `postgres`, `nats` or `duq`; without the profile no container of `engine` exists and the stack is healthy; the
      service `duq` has no runtime mount and no volume `engine-data`

## 2. Code

- [ ] 2.1 `proto/duq/engine/v1/engine.proto`, `proto/buf.gen.yaml` with `protoc-gen-go-grpc`, generated code (D-1)
- [ ] 2.2 `internal/engine/remote` (D-1); `engine.Adapter.Runtime` (D-2)
- [ ] 2.3 `cmd/duq-engine` (D-4, D-6)
- [ ] 2.4 `cmd/duq-gateway`: the gRPC listener, the engine, `login` (D-3, D-6)
- [ ] 2.5 `cmd/duq`: `remote.Client`; removal of `login.go` and of the adapter (D-5)
- [ ] 2.6 `0008_seal_credentials.go`, `migrations.Up`; removal of `internal/credentials/postgres` (D-7)
- [ ] 2.7 `internal/engine/antigravity` (D-8)
- [ ] 2.8 `Dockerfile`, `deploy/compose.yaml`, `deploy/.env.example`, `internal/install`, `.golangci.yaml`
- [ ] 2.9 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`

## 3. Checks

- [ ] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 3.2 Pull request, `ci` green on its head commit, merged by rebase

## 4. Production

- [ ] 4.1 `Deployment seals the kept sign-in`, `The owner is answered by the model through the gateway`
- [ ] 4.2 `The core's container holds no runtime and no engine key`, `The runtime's container reaches only the gateway`
- [ ] 4.3 `The engine is switched to a subscription runtime and back` with `claude` and with `antigravity`,
      `The Antigravity runtime is given a clean environment`
- [ ] 4.4 `A stopped runtime's service fails the turn`

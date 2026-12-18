## 1. Tests

Unit tests by the rule of `test-pyramid`, each written before its code and seen to fail; the last item is the
integration test of this change.

- [ ] 1.1 `internal/engine/remote`, client and server joined by `bufconn`: a `Step` returns the reply of the served
      engine, calls `Watch` in order, maps each named error so that `errors.Is` holds and the text is kept, maps
      another error to its text, and cancels the served call when the caller's context is cancelled; a connection
      without a server fails the call at once (D-1)
- [ ] 1.2 `internal/engine/remote`: `Load`, `Save`, `Remove` through client and server act on `secretstest`; `Load`
      of nothing reports that nothing is kept; another row of the store is untouched (D-1)
- [ ] 1.3 `internal/migrations`: the function that turns rows of `credentials` into sealed rows of `secrets` (D-7)
- [ ] 1.4 `internal/engine/antigravity`: the runtime's command has exactly the three variables (D-8)
- [ ] 1.5 `cmd/duq-engine`, `cmd/duq-gateway`, `cmd/duq`, by their functions: an unknown argument, a missing
      variable, an adapter without a runtime, `duq-gateway login` refusing an adapter with one, the core without
      `DUQ_GATEWAY_ADDR` (D-4, D-5, D-6)
- [ ] 1.6 `internal/install`: the status and the sign-in run in `gateway` or `engine` by the adapter;
      `COMPOSE_PROFILES` is `runtime` or empty (D-4, D-6)
- [ ] 1.7 `deploy`: the embedded `compose.yaml` parsed: the service `engine` and what `duq` lost (D-4)
- [ ] 1.8 Integration: `test/integration`: a database at the schema before this change with a row of `credentials`
      has, after the migrations, the sealed row and no table `credentials`; `test/compose`: with the profile the
      service `engine` is healthy and resolves `gateway` but not `postgres`, `nats` or `duq`; without it no container
      of `engine` exists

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

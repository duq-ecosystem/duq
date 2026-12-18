# Tasks

Every task that writes code goes by the cycle of `AGENTS.md`, one scenario at a time: one test, seen to fail for the
reason expected, then only the code that makes it pass. A task names its scenarios; it is done when its command is
green. The unit tests follow the rule of `test-pyramid`.

## 1. The provider through the gateway

- [ ] 1.1 `engine.Adapter.Runtime` and `Authorize` (D-1, D-2): each registered adapter states whether it has a
      runtime; `native` sets the bearer key on a request; the installer installs a runtime only for an adapter that
      has one. Verified by `go test ./internal/engine/... ./internal/install/...`
- [ ] 1.2 `internal/engine/native` built without credentials (D-2), on an `http.RoundTripper` of the test: a step
      sends no `Authorization`; the status 401 is a signed-out engine. Verified by
      `go test ./internal/engine/native/`
- [ ] 1.3 `internal/gateway/provider` (D-2), the handler called with `httptest.NewRecorder` and a transport of the
      test, on `secretstest`: the kept key is added and the path kept; the answer passes back as it arrives; no kept
      secret answers 401 and calls no provider; a cancelled request cancels the outbound one. Verified by
      `go test ./internal/gateway/provider/`

## 2. The engine port over gRPC

- [ ] 2.1 `internal/engine/remote`, the engine's client and server joined by `bufconn` (D-4): a `Step` returns the
      reply of the served engine; `Watch` is called in order; each named error keeps its name for `errors.Is` and
      its text; another error keeps its text; a cancelled caller cancels the served call; a connection without a
      server fails the call at once. Verified by `go test ./internal/engine/remote/`
- [ ] 2.2 `internal/engine/remote`, the credentials' client and server (D-3, D-4), on `secretstest`: `Save` then
      `Load`; `Load` of nothing reports that nothing is kept; `Remove`; another row of the store is untouched.
      Verified by `go test ./internal/engine/remote/`
- [ ] 2.3 `internal/engine/antigravity` (D-9): the runtime's command has exactly the three variables. Verified by
      `go test ./internal/engine/antigravity/`

## 3. The secrets

- [ ] 3.1 `0008_drop_credentials.sql`; removal of `internal/credentials/postgres` (D-8): in `test/integration` the
      migrated database has the table `secrets` and no table `credentials`. Verified by the pipeline's
      `go test ./test/integration/`

## 4. The programs

- [ ] 4.1 `cmd/duq-engine`, by the function its `main` calls (D-5): an unknown argument; an extra argument; a missing
      variable, each named, by the adapter's kind; an invalid variable; an adapter without a runtime is refused by
      the run; the health check on a `bufconn` server that serves and one that does not. Verified by
      `go test ./cmd/duq-engine/`
- [ ] 4.2 `duq-engine login` and `login --status` (D-5), moved from `cmd/duq` with their tests: a refused attempt is
      shown and a new one starts; another failure ends the sign-in; a failure of the credentials service names
      `DUQ_GATEWAY_ENGINE_SOCKET` and gives the status 2 under `--status`. Verified by `go test ./cmd/duq-engine/`
- [ ] 4.3 `cmd/duq-gateway` (D-2, D-3): a missing `DUQ_ENGINE_URL` or `DUQ_GATEWAY_PROVIDER_ADDR` is named for an
      adapter with `Authorize` and not read for another; a missing `DUQ_GATEWAY_ENGINE_SOCKET` is named. Verified by
      `go test ./cmd/duq-gateway/`
- [ ] 4.4 `cmd/duq` (D-1): the engine is built in the process for an adapter without a runtime and is
      `remote.Client` for one with it; a missing `DUQ_ENGINE_URL` or `DUQ_ENGINE_ADDR` is named by the adapter's
      kind; `login` is an unknown command; removal of `login.go`. Verified by `go test ./cmd/duq/`

## 5. The stack and the installer

- [ ] 5.1 `Dockerfile`, `deploy/compose.yaml`, `deploy/.env.example` (D-6): a test of the embedded `compose.yaml`:
      the service `engine`, its profile and network, the volume `engine-socket`, and what `duq` lost. Verified by
      `go test ./deploy/`
- [ ] 5.2 `internal/install` (D-6, D-7): the status and the sign-in run in the service `engine` for every adapter,
      after the pairing; `COMPOSE_PROFILES` is `runtime` or empty. Verified by `go test ./internal/install/...`
- [ ] 5.3 `.golangci.yaml` (D-10): the import rules of the registry and of `internal/gateway/provider`. Verified by
      `go tool -modfile=tools/deps/go.mod golangci-lint run`
- [ ] 5.4 `test/compose`: with the profile the service `engine` is healthy and resolves `duq` but not `gateway`,
      `postgres` or `nats`; without it no container of `engine` exists. Verified by the pipeline's
      `go test ./test/compose/`
- [ ] 5.5 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`. Verified by
      `openspec validate --all --strict` and by reading the table of `AGENTS.md` against the tree

## 6. Checks

- [ ] 6.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 6.2 Pull request, `ci` green on its head commit, merged by rebase

## 7. Production

- [ ] 7.1 `A clean installation keeps the engine's key in the store`, `The owner is answered by the model through
      the gateway`, observed on the production installation and in Telegram
- [ ] 7.2 `The core's container holds no runtime and no engine key`, `The runtime's container does not reach the
      database or the bus`, observed in the containers
- [ ] 7.3 `The engine is switched to a subscription runtime and back` with `claude` and with `antigravity`,
      `The Antigravity runtime is given a clean environment`, observed on the production installation
- [ ] 7.4 `A stopped runtime's service fails the turn`, observed in Telegram

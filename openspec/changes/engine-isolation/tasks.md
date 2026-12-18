# Tasks

Every task that writes code goes by the cycle of `AGENTS.md`, one scenario at a time: one test, seen to fail for the
reason expected, then only the code that makes it pass. A task names its scenarios; it is done when its command is
green. The unit tests follow the rule of `test-pyramid`.

## 1. The engine port over gRPC

- [ ] 1.1 `internal/engine/remote`, the engine's client and server joined by `bufconn` (D-1): a `Step` returns the
      reply of the served engine; `Watch` is called in order; each named error keeps its name for `errors.Is` and
      its text; another error keeps its text; a cancelled caller cancels the served call; a connection without a
      server fails the call at once. Verified by `go test ./internal/engine/remote/`
- [ ] 1.2 `internal/engine/remote`, the credentials' client and server (D-1), on `secretstest`: `Save` then `Load`;
      `Load` of nothing reports that nothing is kept; `Remove`; another row of the store is untouched. Verified by
      `go test ./internal/engine/remote/`

## 2. The adapters

- [ ] 2.1 `engine.Adapter.Runtime` (D-2): each registered adapter states it; the installer installs a runtime only
      for an adapter that has one. Verified by `go test ./internal/engine/... ./internal/install/...`
- [ ] 2.2 `internal/engine/antigravity` (D-8): the runtime's command has exactly the three variables. Verified by
      `go test ./internal/engine/antigravity/`

## 3. The secrets move

- [ ] 3.1 `internal/migrations` (D-7): the function that turns rows of `credentials` into sealed rows of `secrets`:
      a row becomes `engine/<name>`; no rows give none; a sealing failure is returned. Verified by
      `go test ./internal/migrations/`
- [ ] 3.2 `0008_seal_credentials.go` registered and `migrations.Up` given the sealing; removal of
      `internal/credentials/postgres` (D-7): in `test/integration` a database at the schema before this change with
      a row of `credentials` has, after the migrations, the sealed row and no table `credentials`. Verified by the
      pipeline's `go test ./test/integration/`

## 4. The programs

- [ ] 4.1 `cmd/duq-engine`, by the function its `main` calls (D-4): an unknown argument; an extra argument; a missing
      variable, each named; an invalid variable; an adapter without a runtime is refused; the health check on a
      `bufconn` server that serves and one that does not. Verified by `go test ./cmd/duq-engine/`
- [ ] 4.2 `duq-engine login` and `login --status` (D-6): an adapter without a runtime is sent to `duq-gateway login`,
      with the status 2 under `--status`; a refused attempt is shown and a new one starts; another failure ends the
      sign-in. Verified by `go test ./cmd/duq-engine/`
- [ ] 4.3 `cmd/duq-gateway` (D-3, D-6): the gRPC listener with the engine and the credentials; `login` and
      `login --status` for an adapter without a runtime; an adapter with one is sent to `duq-engine login`. Verified
      by `go test ./cmd/duq-gateway/`
- [ ] 4.4 `cmd/duq` (D-5): the engine is `remote.Client`; `login` is refused; the core without `DUQ_GATEWAY_ADDR`
      names it; removal of `login.go` and of the adapter. Verified by `go test ./cmd/duq/`

## 5. The stack and the installer

- [ ] 5.1 `Dockerfile`, `deploy/compose.yaml`, `deploy/.env.example` (D-4): a test of the embedded `compose.yaml`:
      the service `engine`, its profile and network, and what `duq` lost. Verified by `go test ./deploy/`
- [ ] 5.2 `internal/install` (D-4, D-6): the status and the sign-in run in `gateway` or `engine` by the adapter;
      `COMPOSE_PROFILES` is `runtime` or empty. Verified by `go test ./internal/install/...`
- [ ] 5.3 `.golangci.yaml`: the import rules of `internal/engine/remote` and of the registry. Verified by
      `go tool -modfile=tools/deps/go.mod golangci-lint run`
- [ ] 5.4 `test/compose`: with the profile the service `engine` is healthy and resolves `gateway` but not `postgres`,
      `nats` or `duq`; without it no container of `engine` exists. Verified by the pipeline's
      `go test ./test/compose/`
- [ ] 5.5 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`. Verified by
      `openspec validate --all --strict` and by reading the table of `AGENTS.md` against the tree

## 6. Checks

- [ ] 6.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 6.2 Pull request, `ci` green on its head commit, merged by rebase

## 7. Production

- [ ] 7.1 `Deployment seals the kept sign-in`, `The owner is answered by the model through the gateway`, observed on
      the production installation and in Telegram
- [ ] 7.2 `The core's container holds no runtime and no engine key`, `The runtime's container reaches only the
      gateway`, observed in the containers
- [ ] 7.3 `The engine is switched to a subscription runtime and back` with `claude` and with `antigravity`,
      `The Antigravity runtime is given a clean environment`, observed on the production installation
- [ ] 7.4 `A stopped runtime's service fails the turn`, observed in Telegram

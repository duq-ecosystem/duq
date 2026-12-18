# Tasks

Every task that writes code goes by the cycle of `AGENTS.md`, one scenario at a time: one test, seen to fail for the
reason expected, then only the code that makes it pass. A task names its scenarios; it is done when its command is
green. The unit tests follow the rule of `test-pyramid`.

## 1. The engine port over gRPC

- [x] 1.1 `engine.Adapter.Runtime` (D-1): each registered adapter states whether it has a runtime; the installer
      installs a runtime only for an adapter that has one. Verified by
      `go test ./internal/engine/... ./internal/install/...`
- [x] 1.2 `internal/engine/remote`, the client and the server joined by `bufconn` (D-2): a `Step` returns the reply
      of the served engine; `Watch` is called in order; each named error keeps its name for `errors.Is` and its
      text; another error keeps its text; a cancelled caller cancels the served call; a connection without a server
      fails the call at once. Verified by `go test ./internal/engine/remote/`
- [x] 1.3 `internal/engine/antigravity` (D-7): the runtime's command has exactly the three variables. Verified by
      `go test ./internal/engine/antigravity/`

## 2. The runtime's sign-in

- [x] 2.1 `internal/credentials/file` (D-4), in `t.TempDir()`: `Save` then `Load`; the file's mode is 0600; `Load`
      of nothing reports that nothing is kept; `Remove`, also of nothing. Verified by
      `go test ./internal/credentials/file/`
- [x] 2.2 `duq login` (D-4): for an adapter with a runtime the credentials are the file and neither
      `DUQ_POSTGRES_DSN` nor `DUQ_STORE_KEY` is read; for one without, the store, as before. Verified by
      `go test ./cmd/duq/`

## 3. The programs

- [x] 3.1 `duq engine`, by the function `main` calls (D-3): an extra argument; a missing variable, each named; an
      invalid variable; an adapter without a runtime is refused; `engine healthcheck` on a `bufconn` server that
      serves and one that does not. Verified by `go test ./cmd/duq/`
- [x] 3.2 The core (D-1): the engine is built in the process for an adapter without a runtime and is
      `remote.Client` for one with it; a missing `DUQ_ENGINE_ADDR` is named; `DUQ_ENGINE_COMMAND` and
      `DUQ_ENGINE_DIR` are not read for a runtime. Verified by `go test ./cmd/duq/`

## 4. The stack and the installer

- [x] 4.1 `deploy/compose.yaml`, `deploy/.env.example` (D-5): a test of the embedded `compose.yaml`: the service
      `engine`, its command, profile, network, mounts and five variables, and what `duq` lost. Verified by
      `go test ./deploy/`
- [x] 4.2 `internal/install` (D-5, D-6): the status and the sign-in run in the service `engine` for an adapter with
      a runtime and in `duq` otherwise; `COMPOSE_PROFILES` is `runtime` or empty. Verified by
      `go test ./internal/install/...`
- [x] 4.3 `.golangci.yaml` (D-8). Verified by `go tool -modfile=tools/deps/go.mod golangci-lint run`
- [ ] 4.4 `test/compose`: with the profile the service `engine` is healthy and resolves `duq` but neither `postgres`
      nor `nats`; without it no container of `engine` exists. Verified by the pipeline's `go test ./test/compose/`
- [x] 4.5 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`. Verified by
      `openspec validate --all --strict` and by reading the table of `AGENTS.md` against the tree

## 5. Checks

- [ ] 5.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 5.2 Pull request, `ci` green on its head commit, merged by rebase

## 6. Production

- [ ] 6.1 `The core's container holds no runtime`, `The runtime's container holds nothing of Duq`, observed in the
      containers
- [ ] 6.2 `The engine is switched to a subscription runtime and back` with `claude` and with `antigravity`,
      `The Antigravity runtime is given a clean environment`, `Login keeps the subscription token`, observed on the
      production installation
- [ ] 6.3 `A stopped runtime's service fails the turn`, observed in Telegram

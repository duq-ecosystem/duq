# Tasks

Every task that writes code goes by the cycle of `AGENTS.md`, one scenario at a time: one test, seen to fail for the
reason expected, then only the code that makes it pass. A task names its scenarios; it is done when its command is
green. The unit tests follow the rule of `test-pyramid`.

## 1. The store of secrets

- [ ] 1.1 The sealing in `internal/secrets` (D-3): a sealed value opens with its key and its name; it does not open
      with another key or under another name; two sealings of one value differ; a key that is not 64 hexadecimal
      digits is refused. Verified by `go test ./internal/secrets/`
- [ ] 1.2 `internal/secrets/secretstest` (D-3): the contract suite of `Get`, `Put`, `Delete` and `ErrNotFound`, one
      scenario at a time against the in-memory store. Verified by `go test ./internal/secrets/...`
- [ ] 1.3 `0007_secrets.sql` and `internal/secrets/postgres` (D-3, D-7): in `test/integration` the contract suite of
      `secretstest` runs against the adapter, and the column `sealed` does not contain the value. Verified by the
      pipeline's `go test ./test/integration/`

## 2. The channel between the core and the gateway

- [ ] 2.1 The subjects `duq.channel.<name>.send` and `duq.channel.<name>.draft` in `internal/bus` (D-6): a subject of
      a valid name, a refused name. Verified by `go test ./internal/bus/`
- [ ] 2.2 `internal/channel/bus` (D-6), on an injected request function: a reply; a reply with `Duq-Error`; `later`
      of a draft; the bus's error of no responders. Verified by `go test ./internal/channel/bus/`
- [ ] 2.3 `channel.Adapter.New` takes the credential, and the Telegram adapter reads no token variable (D-4): the
      adapter's tests of its variables without the token; a missing credential is refused. Verified by
      `go test ./internal/channel/...`

## 3. The gateway's application

- [ ] 3.1 `internal/gateway`: `accept` moves from `internal/agent` with its tests, on `identitytest` and `inboxtest`
      (D-5): each test of the owner check and of the start signal, moved one at a time. Verified by
      `go test ./internal/gateway/ ./internal/agent/`
- [ ] 3.2 `internal/gateway`: the responders of send and draft on a channel of the test (D-6): a sent text reaches
      the channel; a draft returns `later`; a channel's error becomes the reply's error. Verified by
      `go test ./internal/gateway/`
- [ ] 3.3 `internal/agent` without `accept` and `receive`, on the narrower channel (D-5, D-6): its tests pass
      unchanged in what they assert. Verified by `go test ./internal/agent/`

## 4. The program `duq-gateway`

- [ ] 4.1 `cmd/duq-gateway`, by the function its `main` calls (D-1, D-2): an unknown argument; a missing variable; a
      store key of a wrong form; the health handler. Verified by `go test ./cmd/duq-gateway/`
- [ ] 4.2 `duq-gateway credential` (D-8): the value read from standard input is kept; an empty input is refused;
      `--status` exits with 0, 1 for no credential, 1 for a refused one, and 2, on the in-memory store and a channel of
      the test. Verified by `go test ./cmd/duq-gateway/`
- [ ] 4.3 `duq-gateway pair` moves from `cmd/duq` with its tests (D-9), and opening the channel without a credential
      is refused (D-4). Verified by `go test ./cmd/duq-gateway/ ./cmd/duq/`
- [ ] 4.4 `cmd/duq` without the channel adapter, the migrations and `pair` (D-1, D-7): the core refuses `pair`; it
      names a missing variable of the bus. Verified by `go test ./cmd/duq/`

## 5. The stack and the installer

- [ ] 5.1 `Dockerfile`, `deploy/compose.yaml`, `deploy/.env.example` (D-1, D-2): a test of the embedded
      `compose.yaml`, parsed with `go.yaml.in/yaml/v3`: the services, `depends_on` of `duq`, and which service names
      which variable. Verified by `go test ./deploy/`
- [ ] 5.2 `internal/install` (D-10): the credential is taken from the environment, then asked; the written `.env` holds a store key of 64 hexadecimal digits and no credential variable; an
      existing store key is kept. Verified by `go test ./internal/install/...`
- [ ] 5.3 `.golangci.yaml` (D-11): the import rules of the new packages. Verified by
      `go tool -modfile=tools/deps/go.mod golangci-lint run`
- [ ] 5.4 `test/compose`: the stack starts with four healthy services and the core starts after the gateway.
      Verified by the pipeline's `go test ./test/compose/`
- [ ] 5.5 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`, `VERSION` and its notes.
      Verified by `openspec validate --all --strict` and by reading the table of `AGENTS.md` against the tree

## 6. Checks

- [ ] 6.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 6.2 Pull request, `ci` green on its head commit, merged by rebase

## 7. Production

- [ ] 7.1 `A clean installation keeps the bot token in the store`, observed on the production installation
- [ ] 7.2 `The owner is answered through the gateway`, `A stranger is answered by the gateway`, observed in Telegram
- [ ] 7.3 `The core holds no key of a channel`, `The store holds no readable token`, observed in the containers and
      the table
- [ ] 7.4 `A stopped gateway stops the core and keeps the next message`, observed in Telegram

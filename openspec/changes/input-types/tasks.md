# Tasks

Every task that writes code goes by the cycle of `AGENTS.md`, one scenario at a time: one test, seen to fail for the
reason expected, then only the code that makes it pass. A task names its scenarios; it is done when its command is
green. The unit tests follow the rule of `test-pyramid`.

## 1. The journal as the queue

- [ ] 1.1 `internal/agent` (D-1), on `journaltest`: an accepted message of the owner is one `input.received`; the
      same message handed twice is recorded once and answered once; an append that fails fails the handing over; an
      input appended before a restart is answered after it; the start appends the input of its version. Removal of
      `consume` and of the agent's inbox. Verified by `go test ./internal/agent/`
- [ ] 1.2 `internal/agent` (D-2): a message's input has the kind `message`; the version's input has the kind
      `version`; the last greeted version is read by the kind; a journal with an input of an unknown kind fails the
      start with its line. Verified by `go test ./internal/agent/`

## 2. The stack without NATS

- [ ] 2.1 `cmd/duq` (D-3): `DUQ_NATS_URL` is not read; the health body has two fields, 200 and 503 by the ping.
      Verified by `go test ./cmd/duq/`
- [ ] 2.2 Removal of `internal/inbox`, `internal/bus`, `proto/duq/inbox` and its generated code, of `nats.go` from
      `go.mod`; `proto/buf.yaml` (D-3). Verified by `go build ./...`, `go mod tidy` leaving no difference, and
      `go tool -modfile=tools/deps/go.mod buf lint proto`
- [ ] 2.3 `deploy/compose.yaml`, `deploy/.env.example` (D-3): a test of the embedded files: no service `nats`, no
      volume `nats-data`, no variable that names NATS. Verified by `go test ./deploy/`
- [ ] 2.4 `internal/install` (D-4): the step is named `Database`. Verified by `go test ./internal/install/...`
- [ ] 2.5 `.golangci.yaml` (D-5). Verified by `go tool -modfile=tools/deps/go.mod golangci-lint run`, and by a file
      that imports `github.com/nats-io/nats.go` failing it
- [ ] 2.6 `test/integration` starts Postgres only; `test/compose`: the started stack has no container of NATS.
      Verified by the pipeline's `go test ./test/integration/ ./test/compose/`
- [ ] 2.7 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`. Verified by
      `openspec validate --all --strict` and by reading the table of `AGENTS.md` against the tree

- [ ] 2.8 `internal/version/VERSION` holds `0.0.0.1`, and `internal/version/notes/0.0.0.1.md` tells the owner what the
      four changes brought. Verified by `go test ./internal/version/... ./internal/agent/`

## 3. Checks

- [ ] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 3.2 Pull request, `ci` green on its head commit, merged by rebase

## 4. Production

- [ ] 4.1 `The stack runs without a message broker`, observed on the production installation
- [ ] 4.2 `An input is a fact of the journal with its kind`, `A message accepted before a restart is answered`,
      observed in Telegram and in the table `events`

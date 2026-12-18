# Tasks

Every task that writes code goes by the cycle of `AGENTS.md`, one scenario at a time: one test, seen to fail for the
reason expected, then only the code that makes it pass. A test that is moved and passes on its first run is a
regression test and is not made to fail. A task is done when its command is green.

## 1. The ports in memory

- [x] 1.1 `internal/journal/journaltest` (D-3): the contract suite, one scenario at a time (appended events are read
      in order), then the in-memory journal that passes it. Verified by `go test ./internal/journal/...`
- [x] 1.2 `internal/inbox/inboxtest` (D-3): an input is consumed; an origin put twice is delivered once; an invalid
      input is refused. Verified by `go test ./internal/inbox/...`
- [x] 1.3 `internal/identity/identitytest` (D-3): one owner; pairing again replaces the account of that channel;
      pairing the same account keeps one; an unknown account resolves to nobody; a second owner is refused. Verified
      by `go test ./internal/identity/...`

## 2. The unit tests

- [x] 2.1 The boundaries of D-6 in `internal/channel/telegram`, `internal/engine/native` and
      `internal/engine/claude`, each with the tests that used a listener, the machine's environment or a helper
      program, moved one at a time. Verified by `go test ./internal/channel/... ./internal/engine/...`
- [x] 2.2 `internal/agent`: each test moved onto the packages of group 1 and a transport of the test, with
      `t.Parallel()`; the container helpers and `TestMain` removed. Verified by `go test ./internal/agent/`
- [x] 2.3 `cmd/duq` (D-4): the function `main` calls, with one unit test for every test of `test/e2e` whose subject
      is the core's arguments, configuration, exit status or text, moved one at a time. Verified by
      `go test ./cmd/duq/`
- [x] 2.4 `cmd/duq-node` (D-4): the same for the node. Verified by `go test ./cmd/duq-node/`
- [x] 2.5 The test that `scripts/install.sh` and `deploy/.env.example` name one image moves to the package `deploy`.
      Verified by `go test ./deploy/`

## 3. The integration tests

- [x] 3.1 `test/integration` (D-2): `TestMain` that starts one Postgres and one NATS and nothing under `-short`; the
      migrations apply and a second time change nothing; the contract suites of group 1 against the adapters of
      Postgres and JetStream; the database refuses a second owner; the bus's request, reply and error header.
      Verified by the pipeline's `go test ./test/integration/` and by `go test -short ./test/integration/`
- [x] 3.2 `test/integration` (D-2): the two contract tests of the vendors' CLIs, the pass-through of a
      pseudo-terminal to a started program, and the connections to an address nothing listens at, moved from their
      packages. Verified by the pipeline's `go test ./test/integration/`
- [x] 3.3 `test/compose` (D-2): `TestMain` starts nothing under `-short`; the test of `SIGINT` at the installer's
      first question. Verified by the pipeline's `go test ./test/compose/` and by `go test -short ./test/compose/`
- [x] 3.4 Removal of `test/e2e` and of `internal/identity/postgres/postgres_test.go`. Verified by
      `go test -short -race -count=1 ./...` green on a machine without Docker

## 4. The rule

- [x] 4.1 `.golangci.yaml` (D-2, D-3): `testcontainers`, `os/exec` and `time.Sleep` are forbidden in test files
      outside `test/integration` and `test/compose`; a `<port>test` package is imported by test files only. Verified
      by `go tool -modfile=tools/deps/go.mod golangci-lint run`, and by a file that breaks each rule failing it
- [x] 4.2 `AGENTS.md` (the rule, the cycle, the commands, the table rows), `docs/architecture.md` (`A-14`),
      `docs/capabilities.md`. Verified by `openspec validate --all --strict` and by reading the table of `AGENTS.md`
      against the tree

## 5. Checks

- [x] 5.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [x] 5.2 Pull request, `ci` green on its head commit (all tests, with Docker), merged by rebase

## 6. Production

- [ ] 6.1 `Pipeline: The tests step is shorter`, observed on the pipeline run of the merge

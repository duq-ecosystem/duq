## Why

The pipeline of `master` must finish within two minutes; its last green run took 1 minute 40 seconds, of which the
step `Tests` took 34. Those tests start Postgres and NATS in containers, build the programs and run them, and run the
Compose stack. They are not unit tests, and they cannot run where there is no Docker. The project owner decided that
the project's tests are unit tests, fast, and that the tests of another kind are cut and rewritten as unit tests.

The definitions are taken from their authors. Michael Feathers
(<https://www.artima.com/weblogs/viewpost.jsp?thread=126923>): "A test is not a unit test if: It talks to the
database / It communicates across the network / It touches the file system / It can't run at the same time as any of
your other unit tests / You have to do special things to your environment (such as editing config files) to run it."
Google (<https://abseil.io/resources/swe-book/html/ch11.html>): "small tests must run in a single process… you can't
run a third-party program such as a database as part of your test… they aren't allowed to sleep". Kent Beck, Canon
TDD (<https://newsletter.kentbeck.com/p/canon-tdd>): "Write a list of the test scenarios you want to cover", "Turn
exactly one item on the list into an actual, concrete, runnable test", "Change the code to make the test (& all
previous tests) pass", "Optionally refactor to improve the implementation design", "Until the list is empty, go back
to #2".

## What Changes

- Every test of the repository is a unit test, by the rule of `unit-tests`: one process, no database, no broker, no
  container, no other program, no network, no sleep, any order and in parallel.
- The application is tested through its ports with in-memory implementations of them, kept beside each port in a
  package `<port>test` (`journaltest`, `inboxtest`, `identitytest`), each with tests of its own.
- **BREAKING** `test/e2e` and `test/compose` are removed. What they checked of a program's arguments, configuration
  and exit status is checked by unit tests of the function the program's `main` calls. What they checked of Docker,
  Compose, the image, systemd, a real database or a real bus is verified on production (`A-13`), and the scenarios
  that said `Pipeline:` for it lose that word.
- The tests of an SQL adapter and of a JetStream adapter are removed with their containers; those adapters hold
  statements only and are verified on production.
- A test that installs or starts a vendor's runtime, starts any other program, or listens on a port is rewritten on
  an injected boundary or removed.
- The pipeline's step `Tests` runs `go test -race -count=1 ./...` and needs neither Docker nor the image; the
  dependency `testcontainers-go` leaves the module.
- `AGENTS.md` and `A-14` state the rule and the TDD cycle.

## What is stored

Nothing. No table, column, variable or file of an installation changes.

## What is deliberately absent

- No integration or end-to-end test in the repository, and no second test suite, build tag or pipeline for one.
- No server in a test process that stands for an outside system, and no recording of an exchange with one (`A-14`
  stays).
- No mocking framework: a double is a hand-written in-memory implementation of a port of this repository.
- No embedded database or broker in a test.
- No time limit of a test in the repository's own code; the pipeline's two minutes are the limit.

## Capabilities

### New Capabilities

- `unit-tests`: what a test of this repository is, how a port is replaced in a test, and how code is written by TDD.

### Modified Capabilities

- `architecture`: `Scenarios are verified on production` allows an in-memory implementation of the repository's own
  port and names what the pipeline's tests are.
- `foundation`: the pipeline's tests are unit tests and use no image.

## Impact

- Removed: `test/e2e`, `test/compose`, `internal/identity/postgres/postgres_test.go`, the container helpers of
  `internal/agent`'s tests, the tests that install or start a vendor's runtime or another program, the module
  requirement `github.com/testcontainers/testcontainers-go` and its use in `.github/workflows/environment.yaml` and
  `build/ci/Dockerfile`.
- New: `internal/journal/journaltest`, `internal/inbox/inboxtest`, `internal/identity/identitytest`; unit tests of
  `cmd/duq` and `cmd/duq-node` for what `test/e2e` checked of them.
- Changed: `internal/agent`'s tests, `cmd/duq` and `cmd/duq-node` (the function `main` calls takes its arguments,
  its environment and its streams, so that a test calls it), `.github/workflows/ci.yaml`, `AGENTS.md`,
  `docs/architecture.md`, `docs/capabilities.md`, and every spec whose `Pipeline:` scenario was verified by a removed
  test.

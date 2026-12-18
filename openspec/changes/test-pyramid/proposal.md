## Why

The pipeline of `master` must finish within two minutes; its last green run took 1 minute 40 seconds, of which the
step `Tests` took 34. Tests of plain logic (the agent's handling of an input, a program's arguments and
configuration) start Postgres and NATS in containers or build and run the programs, so they are slow and cannot run
without Docker. The project owner decided that the tests follow the practice of the test pyramid: the mass of the
tests are fast unit tests, and only what a unit test cannot show (an SQL statement, a migration, the bus adapter,
`compose.yaml`) is checked against the real thing, with as little started as possible.

The definitions are taken from their authors. Michael Feathers
(<https://www.artima.com/weblogs/viewpost.jsp?thread=126923>): "A test is not a unit test if: It talks to the
database / It communicates across the network / It touches the file system / It can't run at the same time as any of
your other unit tests / You have to do special things to your environment"; and: "Tests that do these things aren't
bad… it is important to be able to separate them from true unit tests so that we can keep a set of tests that we can
run fast". Martin Fowler (<https://martinfowler.com/bliki/TestPyramid.html>): "many more low-level UnitTests than
high level BroadStackTests". Google (<https://abseil.io/resources/swe-book/html/ch13.html>): "A fake is preferred
over other test double techniques", "A fake must have its own tests to ensure that it conforms to the API of its
corresponding real implementation". Kent Beck, Canon TDD (<https://newsletter.kentbeck.com/p/canon-tdd>): "Write a
list of the test scenarios you want to cover", "Turn exactly one item on the list into an actual, concrete, runnable
test", "Change the code to make the test (& all previous tests) pass", "Optionally refactor to improve the
implementation design", "Until the list is empty, go back to #2".

## What Changes

- A test is a unit test unless it is one of the integration tests this change names. `go test -short ./...` runs the
  unit tests only and needs nothing but the Go toolchain.
- The application is tested through its ports with in-memory implementations of them, kept beside each port in a
  package `<port>test` (`journaltest`, `inboxtest`, `identitytest`). Each such package holds the port's contract as
  one suite of tests, which runs against the in-memory implementation as a unit test and against the real adapter as
  an integration test.
- The integration tests live in two packages only. `test/integration` starts one Postgres and one NATS for its whole
  run and checks the migrations and each adapter of them by its port's contract. `test/compose` keeps the tests of
  the image and of `compose.yaml`.
- **BREAKING** `test/e2e` is removed. What it checked of a program's arguments, configuration and exit statuses is
  checked by unit tests of the function the program's `main` calls; what it checked of an adapter moves to
  `test/integration`.
- Nothing the pipeline checks today is lost. A test that installs a vendor's CLI, starts another program or dials a
  closed port moves to `test/integration`; a test that only needed a listener or a helper program for its logic is
  rewritten on an injected boundary.
- The pipeline runs every test as before, by one `go test`. `AGENTS.md` and `A-14` state the rule and the TDD cycle.

## What is stored

Nothing. No table, column, variable or file of an installation changes.

## What is deliberately absent

- No test that starts a container outside `test/integration` and `test/compose`, and no container per test or per
  package: one Postgres and one NATS for the run of `test/integration`.
- No embedded database or broker, and no server in a test that stands for an outside system (`A-14` stays).
- No mocking framework: a double is a hand-written in-memory implementation of a port of this repository.
- No build tag and no second pipeline: the standard flag `-short` separates the unit tests.
- No time limit of a test in the repository's own code; the pipeline's two minutes are the limit.

## Capabilities

### New Capabilities

- `test-pyramid`: what a unit test is, where an integration test is allowed, how a port is replaced in a test, and
  how code is written by TDD.

### Modified Capabilities

- `architecture`: `Scenarios are verified on production` allows an in-memory implementation of the repository's own
  port and names the pipeline's tests.

## Impact

- Removed: `test/e2e`, `internal/identity/postgres/postgres_test.go`, the container helpers of `internal/agent`'s
  tests. Moved to `test/integration`: the contract tests that install a vendor's CLI.
- New: `internal/journal/journaltest`, `internal/inbox/inboxtest`, `internal/identity/identitytest`,
  `test/integration`; unit tests of `cmd/duq` and `cmd/duq-node`.
- Changed: `internal/agent`'s tests, `cmd/duq` and `cmd/duq-node` (the function `main` calls takes its arguments,
  its environment and its streams), `test/compose` (skipped by `-short`), `.golangci.yaml`, `AGENTS.md`,
  `docs/architecture.md`, `docs/capabilities.md`.

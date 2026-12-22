# test-pyramid Specification

## Purpose

The tests of this repository form a pyramid: fast unit tests of the logic are the mass and run anywhere the Go
toolchain runs; a few integration tests check, against the real Postgres, NATS and Docker Compose, what only they can
show.

## Requirements

### Requirement: Tests are unit tests outside two packages
A test outside `test/integration` and `test/compose` SHALL be a unit test: it SHALL run in the test's process and
SHALL NOT start a program, a container or Docker, talk to a database or a message broker, open a network connection
or a listener, sleep, write a file outside `t.TempDir()`, or read the machine's environment. Every unit test SHALL
pass in any order and in parallel with the others.

#### Scenario: Pipeline: The unit tests need only the Go toolchain
- **GIVEN** a machine with the Go toolchain and the module's dependencies, without Docker
- **WHEN** `go test -short -race -count=1 ./...` is run
- **THEN** every package passes, and no container is started

#### Scenario: Pipeline: A unit test that starts a program, a container or sleeps fails the linter
- **WHEN** the linter checks a test file outside `test/integration` and `test/compose` that calls `exec.Command` or
  `time.Sleep`, or imports `testcontainers`
- **THEN** it fails

### Requirement: The real systems are started once, for the tests whose subject they are
The integration tests SHALL be in `test/integration` and `test/compose` only. `test/integration` SHALL start one
Postgres and one NATS for its whole run and SHALL check the migrations, each adapter of Postgres and of JetStream,
the bus, and what needs a program outside the repository. Under `-short` neither package SHALL start anything.

#### Scenario: Pipeline: The migrations apply once
- **GIVEN** the empty database of `test/integration`
- **WHEN** the migrations are applied, and applied again
- **THEN** the first run creates the tables and the second changes nothing

#### Scenario: Pipeline: The vendors' installed CLIs are still checked on every push
- **WHEN** the pipeline runs the tests
- **THEN** `test/integration` has installed the Claude CLI and the Antigravity CLI with their adapters' installer
  commands and has seen each show its sign-in on the owner's terminal

#### Scenario: Pipeline: The integration packages are quiet under the short flag
- **WHEN** `go test -short ./test/...` is run on a machine without Docker
- **THEN** both packages report success without running a test

### Requirement: A port has one contract for its double and its adapter
A test that needs a port of the repository SHALL use the in-memory implementation of that port from the package
`<port>test` beside it. That package SHALL hold the port's contract as one suite, run against the in-memory
implementation as a unit test and against the real adapter in `test/integration`. It SHALL be imported by tests only,
and the repository SHALL hold no other double of a port and no mocking framework.

#### Scenario: Pipeline: The identity's contract holds for the double and for Postgres
- **WHEN** the contract suite of the identity port runs against the in-memory identity and against the adapter of
  Postgres
- **THEN** both pass: one owner exists, pairing again in a channel replaces that channel's account, an unknown
  account resolves to nobody, and a second owner is refused

#### Scenario: Pipeline: The inbox's contract holds for the double and for JetStream
- **WHEN** the contract suite of the inbox port runs against the in-memory inbox and against the adapter of JetStream
- **THEN** both pass: an input is consumed, and two inputs with one origin are delivered once

#### Scenario: Pipeline: A package of doubles is not imported by a program
- **WHEN** the linter checks a file that is not a test and imports a `<port>test` package
- **THEN** it fails

### Requirement: A program is tested by calling its function
The function `main` of each program SHALL call one function that takes the arguments, the environment and the
standard streams and returns the exit code, and the tests of the program's arguments, configuration and exit statuses
SHALL call that function.

#### Scenario: Pipeline: A missing variable is reported without starting a process
- **GIVEN** an environment value without `DUQ_NATS_URL`
- **WHEN** the core's function is called with it
- **THEN** it returns 1 and its standard error is one line that starts with `duq: ` and contains `DUQ_NATS_URL`

### Requirement: Code is written by the cycle of TDD
`AGENTS.md` SHALL state the cycle: list the scenarios; turn exactly one into a test; see it fail for the expected
reason; write only the code that makes it and every earlier test pass; refactor apart from that step; repeat until
the list is empty.

#### Scenario: Pipeline: The rule is where an agent reads it
- **WHEN** `AGENTS.md` is read
- **THEN** its section `Workflow` holds the six steps of the cycle, and its section `Boundaries` holds the rule of a
  unit test and the two packages of the integration tests

### Requirement: The pipeline holds the Go guidelines

The pipeline SHALL fail on an issue of any linter of the list in the design's D-1, with no exclusion for the whole
repository but those the linter configuration states with their reason. A unit test SHALL run in parallel with the
others and SHALL import no adapter of a port: it uses the in-memory implementation of the package `<port>test`.

#### Scenario: Pipeline: The linter reports nothing

- **WHEN** the linter runs on the repository with the linters of D-1 enabled
- **THEN** it reports `0 issues.`

#### Scenario: Pipeline: The tests of the application import no adapter

- **WHEN** the linter runs
- **THEN** its import rule refuses a test of `internal/agent` that imports a package below `internal/channel`,
  `internal/engine`, `internal/journal`, `internal/identity` or `internal/secrets` other than a `<port>test` package

### Requirement: A unit test outside an adapter names no adapter

A unit test whose package is not an adapter's SHALL NOT hold the name of an engine adapter or of a channel adapter.
Where the code under test builds a registered adapter, the test SHALL take the name from the registry.

#### Scenario: Pipeline: The tests of the core run on the registered adapters

- **WHEN** the unit tests run
- **THEN** the tests of the core build it with a channel and an engine taken from the registries, and pass

### Requirement: The deployment has no test

No test of this repository SHALL run `duq deploy`. The deployment SHALL be verified by the pipeline run that deploys a
green push to `master`.

#### Scenario: Pipeline: A green push is deployed with no test of the deployment

- **WHEN** a commit is pushed to `master` and its checks pass
- **THEN** no test of the run ran `duq deploy`, and the run's deployment step is green

### Requirement: The files of the stack have no test of their text

No test of this repository SHALL parse or read `deploy/compose.yaml`, `deploy/.env.example` or `scripts/install.sh`
to compare their text. What they do SHALL be verified on the real Docker Compose by `test/compose` and on the
production installation.

#### Scenario: Pipeline: The package deploy has no test

- **WHEN** the pipeline runs the tests
- **THEN** the package `deploy` has no test file, and the run is green

### Requirement: A test shows a behaviour of this repository's code

A test SHALL fail only when a behaviour of this repository's code is broken. The repository SHALL hold no test that
compares a constant or an embedded file with a copy typed into the test, tests a test double, tests a library, a
vendor's program, Compose or Postgres itself, reads or renders the deployment files, or shows what another test
already shows.

#### Scenario: Pipeline: The suites pass without the tests that showed nothing

- **WHEN** the pipeline runs the linter, the unit tests and the integration tests after the deletion
- **THEN** all pass, and `test/compose` holds only the tests of the installer

### Requirement: A test's failure tells what was called, what came and what was wanted

A test SHALL compare in its own body and report a failed comparison with the function called, the value got and the
value wanted. It SHALL stop at a failure only when it cannot go on, and SHALL NOT panic. It SHALL compare an error
the code names by `errors.Is` or `errors.As`.

#### Scenario: Pipeline: No assertion helper is left

- **WHEN** the tests are searched for a function that takes `testing.TB` or `*testing.T` and only compares its
  arguments and fails
- **THEN** there is none

#### Scenario: Pipeline: The tests pass in any order and in parallel as before

- **WHEN** the unit tests run with `-race -count=1 -shuffle=on`
- **THEN** they pass

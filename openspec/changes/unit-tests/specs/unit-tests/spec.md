## Purpose

The tests of this repository are unit tests: they run fast, anywhere the Go toolchain runs, and tell a developer in
seconds whether the logic holds. What only an outside system can show is verified on production.

## ADDED Requirements

### Requirement: Every test is a unit test
A test of the repository SHALL run in the test's process and SHALL NOT start a program, a container or Docker, talk
to a database or a message broker, open a network connection or a listener, sleep, write a file outside
`t.TempDir()`, or read the machine's environment. Every test SHALL pass in any order and in parallel with the others.

#### Scenario: Pipeline: The tests need only the Go toolchain
- **GIVEN** a machine with the Go toolchain and the module's dependencies, without Docker and without a network
- **WHEN** `go test -race -count=1 ./...` is run
- **THEN** every test passes

#### Scenario: Pipeline: A test file that starts a program or sleeps fails the linter
- **WHEN** the linter checks a test file that calls `exec.Command` or `time.Sleep`
- **THEN** it fails

#### Scenario: Pipeline: The tests step is short
- **WHEN** the pipeline runs on a commit of `master`
- **THEN** its step `Tests` takes less than its step `Tests` took before this change

### Requirement: A port is replaced by its in-memory implementation
A test that needs a port of the repository SHALL use the in-memory implementation of that port from the package
`<port>test` beside it. Each such package SHALL have tests of the behaviour the port states, and SHALL be imported by
tests only. The repository SHALL hold no other double of a port and no mocking framework.

#### Scenario: Pipeline: The in-memory identity keeps one owner
- **GIVEN** the in-memory identity
- **WHEN** an owner is paired in a channel, and paired again in that channel with another account
- **THEN** one owner exists, and the channel holds the second account only

#### Scenario: Pipeline: The in-memory inbox delivers an origin once
- **GIVEN** the in-memory inbox
- **WHEN** two inputs with the same origin are put and the inbox is consumed
- **THEN** one input is delivered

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
  unit test

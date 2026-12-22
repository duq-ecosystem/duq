## MODIFIED Requirements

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

#### Scenario: Pipeline: A unit test that listens, dials or opens a database fails the linter
- **WHEN** the linter checks a test file outside `test/integration` and `test/compose` that calls `net.Listen`,
  `(&net.ListenConfig{}).Listen`, `(&net.Dialer{}).DialContext` or `httptest.NewServer`, or imports
  `github.com/jackc/pgx/v5` or `database/sql`
- **THEN** it fails for each, and the same calls in `cmd/duq/outside.go` and in `test/integration` pass

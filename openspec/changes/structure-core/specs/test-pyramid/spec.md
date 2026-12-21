## REMOVED Requirements

### Requirement: The real systems are started once, for the tests whose subject they are

**Reason**: It names NATS, JetStream and the bus; the repository has none of them.

**Migration**: `The real Postgres is started once for the integration tests` below, with the three scenarios.

### Requirement: A port has one contract for its double and its adapter

**Reason**: Its scenario `The inbox's contract holds for the double and for JetStream` names a port and an adapter
that do not exist.

**Migration**: `A port has one contract suite, kept by its double and its adapter` below: the identity's scenario is
kept, the journal's and the secrets' take the place of the inbox's.

### Requirement: A program is tested by calling its function

**Reason**: Its scenario reads `DUQ_NATS_URL`, a variable no program reads.

**Migration**: `The function main calls is what the tests of a program call` below, with the scenario on a variable
the core reads.

### Requirement: Code is written by the cycle of TDD

**Reason**: Its scenario compares the text of `AGENTS.md` with phrases from it, which shows nothing about the code.

**Migration**: `New behaviour arrives with a test that failed first` below.

## MODIFIED Requirements

### Requirement: The pipeline holds the Go guidelines

The pipeline SHALL fail on an issue of any linter that `.golangci.yaml` enables, with no exclusion for the whole
repository but those that file states with their reason. A unit test SHALL run in parallel with the others. A test of
the application (`internal/agent`) SHALL import no adapter of a port: it uses the in-memory implementation of the
package `<port>test`; the tests of the composition root (`cmd/duq`) build it of the real adapters.

#### Scenario: Pipeline: The linter reports nothing

- **WHEN** the linter runs on the repository with the linters `.golangci.yaml` enables
- **THEN** it reports `0 issues.`

#### Scenario: Pipeline: The tests of the application import no adapter

- **WHEN** the linter runs
- **THEN** its import rule refuses a test of `internal/agent` that imports a package below `internal/channel`,
  `internal/engine`, `internal/journal`, `internal/identity` or `internal/secrets` other than a `<port>test` package

## ADDED Requirements

### Requirement: The real Postgres is started once for the integration tests
The integration tests SHALL be in `test/integration` and `test/compose` only. `test/integration` SHALL start one
Postgres for its whole run, give each test a database of its own in it, and check the migrations, each adapter of
Postgres by its port's contract suite, the built programs, and what needs a program outside the repository.
`test/compose` SHALL run the image and the installer on the real Docker Compose. Under `-short` neither SHALL start
anything.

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

### Requirement: A port has one contract suite, kept by its double and its adapter
A test that needs a port SHALL use the in-memory implementation of the package `<port>test` beside the port. That
package SHALL hold the port's contract as one suite, run against the in-memory implementation as a unit test and
against the real adapter in `test/integration`. It SHALL be imported by tests only; the repository SHALL hold no
other double of a port, no mocking framework and no assertion library.

#### Scenario: Pipeline: The identity's contract holds for the double and for Postgres
- **WHEN** the contract suite of the identity port runs against the in-memory identity and against the adapter of
  Postgres
- **THEN** both pass: one owner exists, pairing again in a channel replaces that channel's account, and an unknown
  account resolves to nobody

#### Scenario: Pipeline: The journal's contract holds for the double and for Postgres
- **WHEN** the contract suite of the journal port runs against the in-memory journal and against the adapter of
  Postgres
- **THEN** both pass: events read back in the order appended, a held origin is refused as a duplicate, and an append
  with a held origin adds none of its events

#### Scenario: Pipeline: The secrets' contract holds for the double and for Postgres
- **WHEN** the contract suite of the secrets port runs against the store in memory and against the adapter of
  Postgres
- **THEN** both pass: a value is read back, a second put replaces it, a name not held is `secrets.ErrNotFound`, and
  a delete of a name not held is no error

#### Scenario: Pipeline: A package of doubles is not imported by a program
- **WHEN** the linter checks a file that is not a test and imports a `<port>test` package
- **THEN** it fails

### Requirement: The function main calls is what the tests of a program call
The function `main` of each program SHALL call one function that takes the arguments, the environment and the
standard streams and returns the exit code, and the tests of the program's arguments, configuration and exit
statuses SHALL call that function.

#### Scenario: Pipeline: A missing variable is reported without starting a process
- **GIVEN** an environment value without `DUQ_POSTGRES_DSN`
- **WHEN** the core's function is called with it
- **THEN** it returns 1 and its standard error is one line that starts with `duq: ` and contains `DUQ_POSTGRES_DSN`

### Requirement: New behaviour arrives with a test that failed first
New behaviour SHALL be written by the cycle of TDD: list the scenarios; turn exactly one into a test; see it fail
for the expected reason; write only the code that makes it and every earlier test pass; refactor apart from that
step; repeat until the list is empty. Every scenario of a spec whose subject is logic of this repository SHALL have
a unit test beside the code.

#### Scenario: Pipeline: Every scenario of logic has a unit test
- **WHEN** the pipeline runs the unit tests of a pull request that implements a change
- **THEN** a test of each scenario of the change whose subject is logic of this repository runs and passes

### Requirement: test-pyramid is built of these packages
The capability SHALL be built of the packages `<port>test` (`internal/journal/journaltest`,
`internal/identity/identitytest`, `internal/secrets/secretstest`, `internal/tools/toolstest`, and those of the
other ports), each the in-memory implementation of its port and the port's contract suite, importing the standard
library, `testing` and its port; of `test/integration`; and of `test/compose`. Nothing but a test file SHALL import
any of them.

#### Scenario: Pipeline: The linter holds the imports of the packages of doubles
- **WHEN** the linter runs on the repository
- **THEN** it reports nothing, and refuses `os/exec` and `testcontainers-go` in a test outside `test/integration`
  and `test/compose`

### Requirement: The contract suite of a port is one function
Each package `<port>test` SHALL offer `New()`, the in-memory implementation, and one function of the suite:
`journaltest.Contract(t *testing.T, open func(t *testing.T) journal.Journal)`,
`identitytest.Contract(t *testing.T, open func(t *testing.T) identity.Identity)`,
`secretstest.Contract(t *testing.T, open func(t *testing.T) secrets.Store)` and
`toolstest.Contract(t *testing.T, open func(t *testing.T) tools.Provider)`. A suite SHALL be a table of named
scenarios and SHALL name no adapter.

#### Scenario: Pipeline: The double of every port of core keeps its contract
- **WHEN** the unit tests of the four packages run
- **THEN** each runs its `Contract` on what its `New` returns, and passes

### Requirement: What test-pyramid stores and reads
The tests SHALL store nothing that outlasts a run: a unit test writes only under `t.TempDir()`, and the Postgres of
`test/integration` is removed at its end. A unit test SHALL read no variable of the machine's environment; the
integration tests need Docker and nothing else of the machine.

#### Scenario: Pipeline: A run of the integration tests leaves no container
- **WHEN** `go test ./test/integration` has ended
- **THEN** no container it started is running

### Requirement: The libraries of the tests
Time in a unit test SHALL pass by `testing/synctest`; an HTTP handler SHALL be called with `net/http/httptest`; an
HTTP client SHALL be given a `http.RoundTripper` of the test; a gRPC pair SHALL be joined by
`google.golang.org/grpc/test/bufconn`. `github.com/testcontainers/testcontainers-go` SHALL start the Postgres of
`test/integration`, and no other package SHALL import it. Values are compared in the test's body, with the
standard library.

#### Scenario: Pipeline: A unit test waits by the fake clock
- **WHEN** the linter checks a test file that calls `time.Sleep`
- **THEN** it fails

### Requirement: The budget of test-pyramid
The tests of a package SHALL be at most its working code, but for `internal/api`, `internal/environment`,
`internal/atomicfile`, `internal/models` and `internal/pairing`, whose budgets bound their tests. Blank and comment
lines left out, the doubles SHALL be at most: `journaltest` 152 lines, `identitytest` 169, `secretstest` 104,
`toolstest` 150; `test/integration` 600. `test/compose` is counted in `install`.

#### Scenario: The packages of test-pyramid are within their budget
- **GIVEN** the commit the production installation runs
- **WHEN** the lines of each of these packages are counted, blank lines and comment lines left out
- **THEN** none is above its number

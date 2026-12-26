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

#### Scenario: Pipeline: A unit test that listens, dials or opens a database fails the linter
- **WHEN** the linter checks a test file outside `test/integration` and `test/compose` that calls `net.Listen`,
  `(&net.ListenConfig{}).Listen`, `(&net.Dialer{}).DialContext` or `httptest.NewServer`, or imports
  `github.com/jackc/pgx/v5` or `database/sql`
- **THEN** it fails for each, and the same calls in `cmd/duq/outside.go` and in `test/integration` pass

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
Each package `<port>test` SHALL offer `New()`, the in-memory implementation, and one function of the suite,
`Contract`, which runs every scenario of the port on an implementation the test opens for it. A suite SHALL be a table of named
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

### Requirement: A double holds only what its contract or a consumer's test reaches

A double of a port SHALL hold no behaviour that only a test of the double itself reaches: what it does is asked by
the port's contract suite or by a test of a package that uses the port. The channel in memory SHALL record the part
of a text it is given without checking it; the rule of a part outside the text is the adapter's and is tested there.

#### Scenario: Pipeline: The doubles keep their contracts and serve their consumers as before

- **WHEN** the unit tests run: the contract suites on the doubles in memory, and the tests of the packages that use
  them
- **THEN** every one passes as before the change, and no test file of a double tests a behaviour no other test
  reaches

### Requirement: A case is tested once

A case that a row of a table test runs SHALL NOT be run again by a test of its own. A scenario whose case is a row
SHALL have its title as the name of the row or as a comment beside it, so that every scenario still names its test.

#### Scenario: Pipeline: The cases of a step's two ends and of a pasted token are rows

- **WHEN** the unit tests of `internal/engine/step` and `internal/engine/claude` run
- **THEN** the rows named by the scenarios of a step whose caller is gone and of a step that outlasts its time limit
  pass, each with the error of its end, without the error of the other and with the error of its stop, and the row
  of a token broken by white space keeps the whole token and starts the CLI once

### Requirement: Every Pipeline scenario is held and every scenario title is unique
`test/specs` SHALL scan specs and change deltas, Go (`*_test.go`), Mini App (`web/**/*.test.ts*`), and speech (`voice/tests/test_*.py`) tests, `.golangci.yaml`, and `.github/workflows/ci.yaml` in process. A `Pipeline:` scenario is held by `func TestPipeline<Title>(`, `def test_pipeline_<title>(`, `Pipeline_<Title>`, `// Pipeline: <title>`, or `# Pipeline: <title>`. It SHALL fail naming every unheld scenario and every duplicate title (open `ADDED` deltas included) with file and line.

#### Scenario: Pipeline: Every Pipeline scenario is held by a test, linter rule, or workflow step
- **WHEN** `go test -short -race -count=1 ./test/specs/...` runs on the repository
- **THEN** it passes with no unheld `Pipeline:` scenario and no duplicate scenario title

#### Scenario: Pipeline: Held forms, unheld scenarios, and duplicates are verified on synthetic inputs
- **WHEN** the unit tests of `test/specs` run on synthetic files including Go, TypeScript, and Python tests and an open change delta
- **THEN** all held forms across Go, TypeScript, Python, linter, and workflow files pass, an unheld scenario is named with its file and line, and a duplicate title in an open or completed change is named with both files and lines

### Requirement: Changed code across Go, Mini App, and speech service is covered by tests
The pipeline SHALL collect coverage for Go, the Mini App (`coverage-web.lcov`), and the speech service (`coverage-voice.xml`), pass all three to SonarQube Cloud without excluding `web/**` or `voice/**`, and run `diff-cover` against `$BASE` with `--fail-under=80` on every pull request and merge group. `lefthook.yml` SHALL configure fast local `commit-msg` and `pre-commit` hooks for commitlint, OpenSpec validation, and `test/specs`.

#### Scenario: Pipeline: Diff coverage checks Go, Mini App, and speech service changes
- **WHEN** the `analysis` job runs on a pull request or merge group
- **THEN** it downloads Go, `coverage-web`, and `coverage-voice` artifacts and runs `diff-cover` against `$BASE` with `--fail-under=80` before SonarQube analysis

### Requirement: Mutation testing verifies test assertions on diffs and full scheduled sweeps
The pipeline SHALL run diff-scoped mutation testing (`mutation-diff`) in parallel on pull requests and unchecked merge groups across changed Go, Mini App, and speech service code, failing on tool errors, assertion-free tests, or efficacy below threshold. On `schedule` (`0 3 * * *`) and `workflow_dispatch` (`target=mutation`), sharded `mutation` and `mutation-report` SHALL finish within the pipeline time limit and save summary and 14-day artifact reports.

#### Scenario: Pipeline: Diff mutation checks changed Go, Mini App, and speech service code
- **WHEN** the `mutation-diff` job runs on a pull request or unchecked merge group
- **THEN** it mutates changed production Go packages, Mini App line ranges, and speech service functions against `$BASE`, writes efficacy and surviving mutants to `$GITHUB_STEP_SUMMARY`, and fails when assertion efficacy falls below threshold

#### Scenario: Pipeline: Scheduled and manual full mutation sweeps save aggregated reports
- **WHEN** the pipeline runs on `schedule` or `workflow_dispatch` with `target=mutation`
- **THEN** the sharded `mutation` matrix and `mutation-report` job complete within the pipeline time limit, publish the unified summary table and surviving mutants to `$GITHUB_STEP_SUMMARY`, and upload the `mutation-report` artifact retained for 14 days

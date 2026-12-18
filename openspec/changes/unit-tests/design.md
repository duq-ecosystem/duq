## Context

Five test files start containers through `testcontainers-go` (`test/e2e/main_test.go`, `core_pair_test.go`,
`node_bus_test.go`, `internal/identity/postgres/postgres_test.go`, `internal/agent/agent_test.go`); `test/compose`
runs Docker Compose; `test/e2e` builds `duq` and `duq-node` and runs them as processes; the contract tests of the
engines `claude` and `antigravity` run the vendor's installer; some tests start `cat`, `true` or `sh`, and two listen
on `127.0.0.1`. The specs hold about a hundred scenarios titled `Pipeline:`.

Google's book on testing doubles (<https://abseil.io/resources/swe-book/html/ch13.html>): "A fake is preferred over
other test double techniques", "A fake is a lightweight implementation of an API… for example, an in-memory
database", "A fake must have its own tests". Alistair Cockburn on the hexagonal architecture
(<https://alistair.cockburn.us/hexagonal-architecture/>): the application is "developed and tested in isolation from
its eventual run-time devices and databases", with "an adapter to a "mock" database, one that sits in memory".

## Goals / Non-Goals

**Goals:** every test is a unit test; `go test ./...` needs only the Go toolchain; the rule is written where an agent
reads it first.

**Non-Goals:** raising coverage; changing behaviour of a program; a new kind of test.

## Decisions

### D-1. The rule of a unit test

A test of this repository:

1. runs in the test's process and starts no other program (no `os/exec`), no container and no Docker;
2. talks to no database and no message broker;
3. opens no network connection and no listener, on the loopback address included; an HTTP handler is called with
   `httptest.NewRecorder`, an HTTP client is given an `http.RoundTripper` of the test, a gRPC pair is joined by
   `google.golang.org/grpc/test/bufconn`, a stream by `net.Pipe`;
4. never sleeps; time passes by the fake clock of `testing/synctest`;
5. writes files only under `t.TempDir()`;
6. reads no environment variable of the machine: a function under test takes its environment as a value;
7. passes in any order and in parallel with every other test.

Item 5 is the one place the rule is softer than Feathers's: the installer's subject is files, and `t.TempDir()` needs
no setup and is removed by the toolchain.

### D-2. A port is replaced by its in-memory implementation

For a port that a test of the application needs, the package `internal/<port>/<port>test` holds one in-memory
implementation of the port's interfaces, with the behaviour the port's comments state (for `identitytest`: one owner,
pairing again replaces the account of that channel; for `inboxtest`: an input put with an origin already put is not
delivered twice; for `journaltest`: appended events are read in order), and a test file that checks that behaviour.
These packages are imported by tests only (`depguard`). No other double of a port exists; a mocking framework is not
added. `A-14` stays: such a package implements a port of this repository and imitates no outside system's protocol.

### D-3. A program is tested by calling its function

`main` of `cmd/duq` and of `cmd/duq-node` calls one function that takes the arguments, the environment as a lookup
function, and the standard streams, and returns the exit code. The unit tests of a program call it. A check that
needs a running database, bus or platform is not reproduced: its scenario is verified on production.

### D-4. What is removed, and what happens to its scenarios

`test/e2e`, `test/compose`, `postgres_test.go` of the identity adapter, the contract tests that install a vendor's
runtime, and every test that breaks D-1 and whose subject is the outside system itself are removed. For each
`Pipeline:` scenario of `openspec/specs` and of the open changes whose test is removed:

- when its subject is logic of this repository (arguments, configuration, an exit status, a text, a choice of the
  installer, the agent's handling of an input), a unit test covers it and the title keeps `Pipeline:`;
- when its subject is Docker, Compose, the image, systemd, a constraint of the database, the bus server, a vendor's
  runtime or a platform, the title loses `Pipeline:` and the scenario is verified on production.

The spec delta of this change lists every retitled scenario as a MODIFIED requirement; the implementer adds them to
`specs/` of this change as the tests are removed, and the change is not done while one removed test has neither a
unit test nor a retitled scenario.

### D-5. The pipeline

The step `Tests` runs `go test -race -count=1 ./...`. `Build the image of the commit` stays, for `Publish`; nothing
orders it before the tests. `build/ci/Dockerfile` and `.github/workflows/environment.yaml` no longer prepare
`testcontainers-go` or its images.

### D-6. TDD

`AGENTS.md` states the cycle of Canon TDD: list the scenarios; turn exactly one into a test; see it fail for the
reason expected; write only the code that makes it and every earlier test pass; refactor apart from that step; repeat
until the list is empty.

## Risks / Trade-offs

- [An SQL statement, a migration or `compose.yaml` that is wrong is found only by the deployment] → the deployment
  verifies the version of the core and of the node and fails the pipeline; the scenario is then fixed before the
  capability is done (`A-13`). Accepted by the owner's decision.
- [An in-memory implementation can drift from the adapter] → it has its own tests of the port's stated behaviour, and
  production verifies the adapter.

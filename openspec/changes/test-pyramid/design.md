## Context

Five test files start containers through `testcontainers-go` (`test/e2e/main_test.go`, `core_pair_test.go`,
`node_bus_test.go`, `internal/identity/postgres/postgres_test.go`, `internal/agent/agent_test.go`); `test/compose`
runs Docker Compose; `test/e2e` builds `duq` and `duq-node` and runs them as processes; the contract tests of the
engines `claude` and `antigravity` run the vendor's installer; some tests start `cat`, `true` or `sh`, and two listen
on `127.0.0.1`. Go runs the tests of each package as a process of its own, so a container started by a package's
tests is started once per such package.

Alistair Cockburn on the hexagonal architecture (<https://alistair.cockburn.us/hexagonal-architecture/>): the
application is "developed and tested in isolation from its eventual run-time devices and databases", with "an adapter
to a "mock" database, one that sits in memory".

## Goals / Non-Goals

**Goals:** logic is tested without Docker, in seconds; the real Postgres, NATS and Compose are started once each and
only by the tests whose subject they are; the rule is written where an agent reads it first.

**Non-Goals:** raising coverage; changing the behaviour of a program; a new pipeline.

## Decisions

### D-1. The rule of a unit test

A unit test:

1. runs in the test's process and starts no other program (no `os/exec`), no container and no Docker;
2. talks to no database and no message broker;
3. opens no network connection and no listener, on the loopback address included; an HTTP handler is called with
   `httptest.NewRecorder`, an HTTP client is given an `http.RoundTripper` of the test, a gRPC pair is joined by
   `google.golang.org/grpc/test/bufconn`, a stream by `net.Pipe`;
4. never sleeps; time passes by the fake clock of `testing/synctest`;
5. writes files only under `t.TempDir()`;
6. reads no environment variable of the machine: a function under test takes its environment as a value;
7. passes in any order and in parallel with every other test (`t.Parallel()`).

Item 5 is softer than Feathers's rule: the installer's subject is files, and `t.TempDir()` needs no setup.

### D-2. Where an integration test is allowed

Only in `test/integration` and `test/compose`. Each of the two has a `TestMain` that parses the flags and, under
`-short`, exits with 0 without starting anything. Every other package holds unit tests only; the linter forbids
`testcontainers`, `os/exec` and `time.Sleep` in test files outside those two packages (`depguard`, `forbidigo`).

`test/integration` starts one Postgres and one NATS with `testcontainers-go`, the images the stack uses, once for
its run. Its tests: the migrations apply to an empty database and a second time change nothing; each adapter of
Postgres and of JetStream passes the contract suite of its port (D-3), each test in a database schema or a stream of
its own so that the tests run in parallel; the bus's request, reply and error header.

`test/compose` keeps what it has: the image and `compose.yaml`, the installer and the deployment on the real Docker
Compose.

### D-3. A port's contract is one suite

The package `internal/<port>/<port>test` holds an in-memory implementation of the port and an exported function that
runs the port's contract against an implementation a constructor returns (for `identitytest`: one owner; pairing
again replaces the account of that channel; an unknown account resolves to nobody; a second owner is refused. For
`inboxtest`: an input is consumed; an origin put twice is delivered once; an invalid input is refused. For
`journaltest`: appended events are read in order). The package's own test runs the suite against the in-memory
implementation, as a unit test; `test/integration` runs the same suite against the real adapter. These packages are
imported by tests only. No other double of a port exists and no mocking framework is added. `A-14` stays: such a
package implements a port of this repository and imitates no outside system's protocol.

### D-4. A program is tested by calling its function

`main` of `cmd/duq` and of `cmd/duq-node` calls one function that takes the arguments, the environment as a lookup
function, and the standard streams, and returns the exit code. The tests of a program's arguments, configuration
and exit statuses call it. `test/e2e` is removed: each of its tests becomes a unit test of that function, or, when
its subject is an adapter, a test of `test/integration`; a test whose subject is a vendor's runtime or a platform is
removed and its scenario, when titled `Pipeline:`, loses that word in the spec delta of this change.

### D-5. TDD

`AGENTS.md` states the cycle of Canon TDD: list the scenarios; turn exactly one into a test; see it fail for the
reason expected; write only the code that makes it and every earlier test pass; refactor apart from that step; repeat
until the list is empty.

## Risks / Trade-offs

- [An in-memory implementation can drift from the adapter] → both pass one contract suite (D-3).
- [The pipeline still starts Docker] → one Postgres, one NATS and the Compose tests, instead of containers in four
  packages and built programs; the step's time is measured before and after (task 4.1).

# Design

## Context

The repository has documents only. `docs/architecture.md` fixes the shape: core P-1, Postgres P-2, NATS JetStream P-3,
node P-4 as a root host service (A-12), all code in Go (A-15), one static `compose.yaml` (A-9), one `.env` (A-10).
This change builds the thinnest version of that shape that starts, is observable, is checked on every change, and is
deployed automatically.

## Goals / Non-Goals

**Goals:**

- Every later capability adds modules to processes that already start, deploy, and pass a pipeline.
- The rules of `AGENTS.md` that a maintained, standard tool can check are checked by that tool from the first commit
  of code. The project writes no checking programs of its own.
- A stranger can clone the repository and start the stack by following the quick start in `README.md`.

**Non-Goals:**

- Everything listed under "Deliberately absent" in `proposal.md`.

## Decisions

### D-1 Module, Go version, layout

Module path `github.com/duq-ecosystem/duq`, `go 1.27.5` in `go.mod` (the patch version matters: `govulncheck` reports
reachable standard-library vulnerabilities in 1.27.4).

| Path | Contents | Read when |
|---|---|---|
| `cmd/duq/main.go` | Core entry point: `duq` (run) and `duq healthcheck` | Changing how the core starts |
| `cmd/duq-node/main.go` | Node entry point: `duq-node` (run) and `duq-node install` | Changing how the node starts |
| `internal/version` | `var Revision string`, set at build time (D-9) | Never edited |
| `internal/bus` | Bus connection (D-4), subjects, headers, request and reply helpers (D-5) | Sending or receiving a bus message |
| `internal/core` | Core configuration, HTTP server, handlers, healthcheck client | Working on the core |
| `internal/node` | Node configuration, information responder, readiness notification, installer | Working on the node |
| `internal/gen` | Go code generated from `proto/` (D-5) | Never edited by hand |
| `proto/` | Protobuf message declarations (D-5) | Adding or changing a bus message |
| `tools/deps/go.mod`, `tools/gitleaks/go.mod` | Separate modules that pin the versions of the development tools (D-11) | Updating a tool |
| `test/e2e` | Black-box tests of the built programs (D-10) | Writing a scenario test |
| `test/compose` | Tests of the image and of the stack started by `docker compose` (D-10) | Changing `compose.yaml` or `Dockerfile` |

The third column is the "Read when" text for the `Repository structure` table of `AGENTS.md`.

`main.go` only, in this order: checks the revision; rejects an unknown first argument; parses the flags of the
subcommand with the standard `flag` package (`flag.ContinueOnError`, `SetOutput(io.Discard)`) and rejects the first
remaining positional argument with `unexpected argument: <argument>`; calls into `internal/`, passing `os.Stdout` as
the log writer; and on any error, including the error returned by the `flag` package, writes `<program>: <error>` to
standard error and exits with code 1. `os.Stdout`, `os.Stderr`, and `os.Exit` appear in no other file of `cmd/` and
`internal/`.

### D-2 Dependencies

| Need | Library | Why this one |
|---|---|---|
| Postgres | `github.com/jackc/pgx/v5` (`pgxpool`) | The maintained native driver |
| Bus | `github.com/nats-io/nats.go` | The official client |
| Messages | `google.golang.org/protobuf` | The official Go Protobuf runtime; its `protoc-gen-go` is declared with a `tool` directive in the main `go.mod`, so generator and runtime always have the same version |
| Configuration | `github.com/caarlos0/env/v11` | Struct tags `required,notEmpty`; its errors name the variable |
| HTTP, JSON, logs, signals, flags, random | standard library: `net/http`, `encoding/json`, `log/slog`, `os/signal`, `flag`, `crypto/rand` | No dependency needed |
| Test containers | `github.com/testcontainers/testcontainers-go` and modules `postgres`, `nats` | Real Postgres and NATS in tests |

No web framework, no CLI framework, no assertion library. Tests use the standard `testing` package and compare JSON
bodies after decoding, not byte by byte.

### D-3 Configuration

Each program has one configuration struct filled by `env.Parse`; its error is returned as is. Further checks, each
returning an error that starts with the variable name:

| Program | Variable | Meaning | Extra check |
|---|---|---|---|
| core | `DUQ_HTTP_ADDR` | Listen address `host:port` | `net.Listen` error is wrapped as `DUQ_HTTP_ADDR: <error>` |
| core | `DUQ_POSTGRES_DSN` | Postgres connection string | `pgxpool.ParseConfig`, wrapped as `DUQ_POSTGRES_DSN: <error>` |
| core | `DUQ_NATS_URL` | Bus URL | error of the connect call (D-4), wrapped as `DUQ_NATS_URL: <error>` |
| node | `DUQ_NODE_NAME` | Node name | pattern of D-5: `DUQ_NODE_NAME: must match <pattern>` |
| node | `DUQ_NODE_NATS_URL` | Bus URL as seen from the node's machine | error of the connect call, wrapped as `DUQ_NODE_NATS_URL: <error>` |

`duq healthcheck` has its own struct with the single field `DUQ_HTTP_ADDR`; it needs neither of the other two
variables. `duq-node install` reads no environment variable.

`NOTIFY_SOCKET` is not configuration of ours: systemd sets it, and the node reads it with `os.LookupEnv` (D-8).

The node's bus variable has its own name because the node reads the operator's `.env` directly (D-8), where the bus
address is the host-side one, while the core receives its three variables from `compose.yaml` (D-6).

### D-4 Bus connection, start and stop order

One function in `internal/bus` connects both programs: `nats.Connect(url, nats.Name(<program>),
nats.RetryOnFailedConnect(true), nats.MaxReconnects(-1), <handlers>)`. With these options the call tries the server
once synchronously: it returns a connected client when the server is reachable, a reconnecting client when it is not,
and an error only for an unparseable URL. Reconnection belongs to the client library; we add no code around it.

Both programs log through `slog.NewJSONHandler(w, nil)`, where `w` is the writer `main.go` passes in. Handlers passed by both programs write one line
each: `bus connected` (connect and reconnect handlers), `bus disconnected` with the error (disconnect handler),
`bus error` (error handler, and a failed reply in the node).

**Core start order:** revision check → configuration (including `pgxpool.ParseConfig`) → bus connect →
`pgxpool.NewWithConfig` (does not connect) → `net.Listen` → `listening` line → serve. Because the bus connect
precedes the listener, a core that has written `listening` next to a reachable bus already reports `nats: true`.

**Core stop order:** the signal cancels the base context of all requests → `http.Server.Shutdown(context.Background())` → bus `Close` →
pool `Close` → return.

**Node start order:** revision check → configuration → bus connect → `Subscribe` → event loop. The connect and
reconnect handlers do a non-blocking send to a channel of capacity 1; the library calls the connect handler for a
synchronous first connection too, from its own goroutine. The loop blocks on the channel and on each event calls `nc.Flush()`; when it succeeds the node, the first time only, sends the readiness
datagram (D-8), and then writes the `ready` line. `Subscribe` is called before the loop starts, so every `Flush` is
ordered after the subscription. A failed `Flush` writes a `bus error` line and nothing else: the connection is gone, and the next connection event
repeats the `Flush`. The same loop
ends on the termination signal.

**Health flag:** `nats` in `GET /health` is `nc.IsConnected()`.

**Intermediate states**, so that every red test fails by an assertion and never by waiting. After task 2.1 both
programs, run without arguments, return at once with exit code 0. `healthcheck` is an unknown command until task
2.4 and `install` until task 3.5. From task 2.2 until task 2.3 the core returns with exit code 0 right after
`net.Listen` succeeds. From task 3.1 until task 3.2 the node returns with exit code 0 right after its configuration
is read and the bus connect call has returned. A test that waits for a line fails when the program's output ends
first. A test that expects a program to exit without a line (scenario "Node fails when the readiness socket is
missing") reads the output to its end and fails when it meets the line.

### D-5 Message contract, subjects, lookup

**Declarations.** `proto/duq/node/v1/info.proto`, package `duq.node.v1`, option
`go_package = "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1;nodev1"`:

```
message InfoRequest {}
message InfoResponse {
  string name = 1;
  string version = 2;
}
```

`buf.yaml` (configuration `version: v2`) at the repository root: one module at `proto`, lint `STANDARD`, breaking
`FILE`. `buf.gen.yaml`: plugin `local: ["go", "tool", "protoc-gen-go"]`, `out: internal/gen`,
`opt: paths=source_relative`. Generated code is committed. Buf is one of the tools of D-11.

**Envelope.** Metadata travels in NATS headers, not in the payload, so that every message type gets it without
repeating fields:

| Header | Set by | Meaning |
|---|---|---|
| `Duq-Request-Id` | requester | Identifier that follows one user-visible action through every process and log line; an empty value counts as absent |
| `Duq-Error` | responder | Present only on a failed reply; its value is the cause; the payload is empty |

`internal/bus` is the only place that knows header names and the subject layout. It exports:

- `NodeNamePattern` = `^[a-z0-9]+(-[a-z0-9]+)*$` — a name is one subject element.
- `NodeInfoSubject(name) string` = `duq.node.<name>.info`.
- `HeaderRequestID`, `HeaderError` — the two header names. Tests write the names literally: they import none of
  the code they test. The one package of this repository a test may import is the generated contract,
  `internal/gen/duq/node/v1`, to encode requests and decode replies.
- `Request(ctx, nc, subject, requestID string, in, out proto.Message) error` — marshals `in`, sets the request
  header, calls `nc.RequestMsgWithContext`; returns `nats.ErrNoResponders` unchanged; returns
  `*RemoteError{Cause string}` for a reply with the error header; returns `*DecodeError{Err error}` when the reply
  does not unmarshal into `out`.
- `Decode(msg *nats.Msg, in proto.Message) (requestID string, err error)` — checks the header first and returns the
  error `missing Duq-Request-Id`; then unmarshals and returns `cannot decode <full message name>: <error>`.
- `Respond(msg *nats.Msg, out proto.Message) error` and `RespondError(msg *nats.Msg, cause string) error`.

**Node handler:** `Decode`; on its error `RespondError` with the error text; otherwise write the `info request` line
and `Respond` with name and revision. An error returned by `Respond` or `RespondError` is written as a `bus error`
line; the node keeps running, as the spec requires while the bus is unreachable.

**Request identifier.** The core's outermost HTTP handler generates 16 bytes from `crypto/rand`, hex-encodes them,
stores the value in the request context, sets `X-Request-Id`, and wraps the `ResponseWriter` to capture the status;
the `http request` line is written inside the wrapper's first `WriteHeader` or `Write`, before the bytes go out, so a
client that has the response can already read the line; when a handler returns without either call, the wrapper
calls `WriteHeader(200)` itself. A handler that fails to write its body writes one line `http write failed` with
`request_id` and the error, and returns. A failure of `crypto/rand` panics: there is no fallback
identifier. The container healthcheck calls `GET /health` every two seconds, so the core's log gains one line per
probe; the log limits of D-6 bound it.

**Lookup handler**, in order, with the exact `error` texts:

| Condition | Status | `error` |
|---|---|---|
| name does not match the pattern | 400 | `invalid node name` |
| `!nc.IsConnected()` | 503 | `bus not connected` |
| `nats.ErrNoResponders` | 404 | `node not found` |
| `*RemoteError` | 502 | `node error: <cause>` |
| `*DecodeError` | 502 | `invalid node reply: <error>` |
| any other error | 503 | `bus request failed: <error>` |
| success | 200 | — body `{"name","version"}` rendered with `encoding/json` |

NATS answers a request with no subscriber immediately, so 404 needs no timeout. The two handlers are registered on
the standard `http.ServeMux` with the patterns `GET /health` and `GET /nodes/{name}`; every other path or method is
answered by the mux itself.

Two nodes with the same name are not prevented; the first reply wins. Uniqueness belongs to the `nodes` capability.

Alternatives rejected: JSON payloads (no schema, no compatibility check); an envelope message wrapping every payload
(an extra encode and decode on each message for two fields NATS already carries as headers).

### D-6 Compose stack

`compose.yaml` has no `name:` and no `container_name:`; the project name comes from the directory or from
`COMPOSE_PROJECT_NAME`. Together with the two port variables this lets several stacks share one machine.

| Service | Image | Settings |
|---|---|---|
| `postgres` | `postgres:18.7@sha256:<digest>` | `POSTGRES_USER=duq`, `POSTGRES_DB=duq`, `POSTGRES_PASSWORD=${DUQ_POSTGRES_PASSWORD:?}`; volume `postgres-data:/var/lib/postgresql`; healthcheck `pg_isready -U duq -d duq` |
| `nats` | `nats:2.15.3-alpine@sha256:<digest>` | command `-js -sd /data -m 8222`; volume `nats-data:/data`; port `127.0.0.1:${DUQ_NATS_PORT:?}:4222`; healthcheck `wget -q -O /dev/null http://127.0.0.1:8222/healthz` |
| `duq` | `${DUQ_IMAGE:?}` | environment `DUQ_HTTP_ADDR=:8080`, `DUQ_POSTGRES_DSN=postgres://duq:${DUQ_POSTGRES_PASSWORD:?}@postgres:5432/duq`, `DUQ_NATS_URL=nats://nats:4222`; port `127.0.0.1:${DUQ_HTTP_PORT:?}:8080`; `depends_on` both others with `condition: service_healthy`; healthcheck `["CMD", "/usr/local/bin/duq", "healthcheck"]` |

All three services: `restart: unless-stopped`; healthcheck `interval: 2s`, `timeout: 5s`, `retries: 30`; and, through
one YAML anchor `x-logging`, `logging: {driver: json-file, options: {max-size: 10m, max-file: "5"}}`.

Every `<digest>` in this document is the digest of that exact tag at implementation time, read with
`docker buildx imagetools inspect <image>:<tag>`.

`.env.example`:

```
# Plain KEY=value lines: no quotes, no spaces, no ${...}. The same file is read by Docker Compose, systemd and sh.
# Always ends in :<tag>.
DUQ_IMAGE=ghcr.io/duq-ecosystem/duq:latest
# Letters, digits, '-' and '_' only: the value is placed inside a connection URL.
DUQ_POSTGRES_PASSWORD=change-me
DUQ_HTTP_PORT=8080
DUQ_NATS_PORT=4222
DUQ_NODE_NAME=server
# Host and port of the bus as the node's machine sees it; the port equals DUQ_NATS_PORT on the server itself.
DUQ_NODE_NATS_URL=nats://127.0.0.1:4222
```

`.gitignore` contains `.env` and `.testout/`. `.dockerignore` contains `.git`, `.env`, `openspec`, `docs`, `.agents`, `.claude`,
`test`, `tools`.

Single sources: image names, in-container ports, and the database name and user live in `compose.yaml` only; the
image repository name lives in `DUQ_IMAGE` of `.env.example` (the workflow and the tests read it from there, the
deployment reads it from the server's `.env`; D-10, D-11, D-15). The Go version lives in `go.mod`.

Accepted repetitions, each stated here so that nobody removes or copies them further: the `Dockerfile` repeats the Go
version in its base image tag, because a `FROM` line cannot read `go.mod` (the build fails when `go.mod` asks for a
newer Go than the image has; an image newer than `go.mod` is the direction Go supports); the bus port appears in
`DUQ_NATS_PORT` and inside `DUQ_NODE_NATS_URL`, because the node may run on a machine where the first variable means
nothing; this document shows `ghcr.io/duq-ecosystem/duq` for readability; the linker flag path
`github.com/duq-ecosystem/duq/internal/version.Revision` is in the `Dockerfile` and in the e2e build helper; the
commands of the pipeline workflow are repeated in the `Commands` section of `AGENTS.md`.

Alternative rejected: separate environment files for the core and the node (A-10 asks for one file). Consequence
accepted: the node's unit also receives `DUQ_POSTGRES_PASSWORD`; the node runs as root on the same machine and could
read the file anyway.

### D-7 Image and healthcheck

`Dockerfile`, two stages: `FROM golang:1.27.5@sha256:<digest> AS build` builds both programs with `CGO_ENABLED=0` and
`-ldflags "-X github.com/duq-ecosystem/duq/internal/version.Revision=${REVISION}"` (build argument `REVISION`; the
stage fails when it is empty); `FROM gcr.io/distroless/static-debian12:nonroot@sha256:<digest>` copies the two
binaries with `COPY --from=build` into `/usr/local/bin/` and sets `ENTRYPOINT ["/usr/local/bin/duq"]`.

The final image has no shell, so the container healthcheck is the core itself: `duq healthcheck` (spec "Core checks
itself from the command line"). It sends the request with `http.NewRequestWithContext` (the context is the one
cancelled by the termination signal) and `http.DefaultClient.Do`, with no timeout of its own; Docker's healthcheck `timeout` ends a
hung probe. Its failure texts: `health status <code>` and the error returned by `Do`.

Alternative rejected: an Alpine final image with `wget`. It saves about twenty lines of Go and adds a shell and a
package set to the image that runs the core.

### D-8 Node as a host service

The node binary reaches the host from the image the stack already uses:

```
sudo docker compose cp duq:/usr/local/bin/duq-node /usr/local/bin/duq-node
sudo duq-node install --env-file "$PWD/.env"
```

`duq-node install` checks its flags (texts in spec "Node install fails loudly"), renders the unit below, writes it —
`os.CreateTemp` in the unit directory, write, `(*os.File).Chmod(0o644)`, close, `os.Rename` onto `duq-node.service`, so that an
existing unit is replaced whole and the mode does not depend on the umask — and runs `systemctl` found through `PATH` three times: `daemon-reload`,
`enable duq-node`, `restart duq-node`. When any step after `os.CreateTemp` fails, the temporary file is removed with
`os.Remove` before the error is returned. Each `systemctl` call runs with its standard error connected to the
standard error of `install` (`main` passes `os.Stderr` in), so the operator sees what `systemctl` said; a failed call
is then reported as `systemctl <arguments>: <error of exec>`, and the unit already written stays in place. It does
not copy the binary: `ExecStart` is `os.Executable()` of the running program.

```
[Unit]
Description=Duq node
After=network-online.target
Wants=network-online.target

[Service]
Type=notify
NotifyAccess=main
TimeoutStartSec=infinity
EnvironmentFile=<env file>
ExecStart=<executable>
Restart=always

[Install]
WantedBy=multi-user.target
```

`Type=notify` makes `systemctl start` and `systemctl restart` return only when the node is connected to the bus and
subscribed. This is the event that lets the installer, the deployment (D-15), and the operator act right after the
command without waiting or probing. `TimeoutStartSec=infinity` keeps systemd from killing a node that waits for a bus
that is not up yet (spec "Processes stay up while the bus is unreachable"); consequences: `install` returns only after
the stack is running, which `README.md` states, and after a reboot the unit stays in the state `activating` until the
stack is up. The datagram is sent with the standard library (`net.Dial("unixgram", …)`, including abstract names that
start with `@`), no dependency.

No `User=` line: systemd system units run as root (A-12).

Testing stays black-box: the test runs the built `duq-node install` with `--unit-dir <temporary directory>` and with
a `PATH` whose first entry holds the fake `systemctl`. The fake (`test/e2e/fakesystemctl/main.go`) is a Go program
that appends its arguments, joined by spaces, as one line to the file named by `FAKE_SYSTEMCTL_LOG` and exits with
the code in `FAKE_SYSTEMCTL_EXIT`; when that code is not 0 it first writes the line `systemctl failed` to standard
error. `--unit-dir` is a documented flag of `install` (default `/etc/systemd/system`),
not a test hook: it is also how an operator installs into `/usr/local/lib/systemd/system`. The readiness test reads
the node's output until `ready` and then reads the socket once with `MSG_DONTWAIT`: the datagram is sent before the
line, so it is already there, and a missing datagram fails the test at once.

Upgrade of a node: the same `docker compose cp` (it replaces the file of a running binary safely), then
`systemctl restart duq-node`. It is what the deployment job runs (D-15) and what `README.md` documents.

Alternatives rejected: a shell install script (A-15); a static unit file in the repository (it cannot know the path of
the operator's `.env`); running the node in a container (A-12).

### D-9 Revision

`internal/version.Revision` has no default. A program whose `Revision` is empty exits at once (spec "Programs carry
their build revision"); there is no `dev` placeholder. The image build sets it to the commit hash; the e2e tests build
with `-ldflags "-X …Revision=e2e"` and assert that value. It is the `version` field of `GET /health` and of the node's
reply. There is no other version number.

### D-10 Tests

All tests are black-box and event-driven; test code neither sleeps nor polls. Every scenario of the spec that is not
a `Pipeline:` scenario is one test function named after it (spec, Purpose). Tests run with `-count=1` (the test
packages import none of the code they test, so the test cache would not see a change in `cmd/` or `internal/`) and
`-p 1` (packages run one after another, so they never compete for a port). There are no build tags.

- `test/e2e`: a build helper builds `cmd/duq`, `cmd/duq-node` (with the revision of D-9, and once more without it
  for the "built without a revision" scenarios) and the fake `systemctl` into a temporary directory with `go build`,
  each on first use by a test, and fails that test when the build fails. `TestMain` reads the Postgres and NATS
  image names from `docker compose --env-file .env.example config --format json`, run with the repository root as
  the working directory, and starts one Postgres container (with `postgres.BasicWaitStrategies()`) and one NATS
  container (the module's default wait) through testcontainers. Each test starts the programs as child processes
  with an explicit environment and reads their standard output line by line until the wanted line arrives, failing
  when the output ends first; that blocking read is the only synchronisation. The start helper registers a cleanup:
  a child that is still running gets `SIGTERM`, is waited for, and must exit with code 0. A "closed port" is
  obtained by listening on `127.0.0.1:0`, taking the port, and closing the listener. For "Node connects when the bus
  appears" the test starts the node against such a port, then starts a second NATS container published on that host
  port, and reads until `ready`. Test responders are plain NATS subscriptions made by the test, followed by
  `Flush`; tests encode and decode messages with the generated package `internal/gen/duq/node/v1`.
- Race detector and coverage: the build helper builds the two programs with
  `-race -cover -coverpkg=./cmd/...,./internal/core/...,./internal/node/...,./internal/bus/...,./internal/version/...`
  and starts every child with `GOCOVERDIR=<repository root>/.testout/covdata`, which `TestMain` empties and creates
  before the tests. `.testout/` is in `.gitignore`. The pipeline turns the data into a total (D-11). `-race` needs
  cgo and a C compiler on the machine that runs the tests; the image build (D-7) stays `CGO_ENABLED=0`.
- `test/compose`: a helper `startStack(t)` reads the image repository from `DUQ_IMAGE` in `.env.example` (the part
  before the last `:`), takes `H` from `git rev-parse HEAD`, and runs
  `docker build --build-arg REVISION=H -t <repository>:H <repository root>`; writes a temporary environment file
  made from `.env.example` with `DUQ_IMAGE` replaced by that tag, the two ports replaced by free ports, and
  `DUQ_NODE_NATS_URL` set to `nats://127.0.0.1:<chosen NATS port>`; runs
  `docker compose --project-name <unique> --env-file <file> up -d --wait`; and registers the cleanup
  `docker compose --project-name <unique> --env-file <file> down -v`. "Stack starts from the example configuration"
  then copies `duq-node` out with `docker compose cp`, starts it as a child process with the variables from the
  file, reads until its `ready` line, and asserts the two endpoints and the published ports. "Container log limits
  are applied" asserts `docker inspect` of the three containers of its own stack. "Stack refuses a missing variable"
  writes the environment file without the variable, runs `up`, and asserts the output and that
  `docker ps -aq --filter label=com.docker.compose.project=<unique>` prints nothing. No test reads or writes `.env`
  in the checkout or touches a project it did not create.

### D-11 Pipeline

**Tools and their versions.** Two modules hold only `tool` directives (one module does not build all four tools:
their shared dependencies resolve to versions `gitleaks` does not compile with):

| Module file | Tools |
|---|---|
| `tools/deps/go.mod` | `github.com/golangci/golangci-lint/v2/cmd/golangci-lint` v2.16.0, `github.com/bufbuild/buf/cmd/buf` v1.76.0, `golang.org/x/vuln/cmd/govulncheck` v1.11.0 |
| `tools/gitleaks/go.mod` | `github.com/zricethezav/gitleaks/v8` v8.30.1 |

Every use, local or in the pipeline, is `go tool -modfile=<module file> <tool> …`, so each version is written once.
`protoc-gen-go` is a `tool` directive of the main `go.mod`.

One workflow, `.github/workflows/ci.yaml`, triggers `push` to `master` and `pull_request`, with
`defaults.run.shell: bash`. Every action is referenced by its full commit hash with the version in a trailing
comment (`uses: actions/checkout@<40 hex> # v7.0.1`); the hashes are those of the tags named below, read at
implementation time. In the steps below `T` stands for `go tool -modfile=tools/deps/go.mod`, `BASE` is
`github.event.before` for a push and `github.event.pull_request.base.sha` for a pull request, and `IMAGE` is the
value of `DUQ_IMAGE` in `.env.example` up to its last `:`.

**Job `check`**, `ubuntu-latest`, `permissions: {contents: read, packages: write}`:

1. `actions/checkout` v7.0.1 with `fetch-depth: 0`.
2. `actions/setup-go` v7.1.0 with `go-version-file: go.mod`.
3. Linter: `T golangci-lint run`
4. Message contract: `T buf lint`; then `rm -r internal/gen`, `T buf generate`, and `git status --porcelain` must
   print nothing; then `T buf breaking --against ".git#ref=$BASE"`, skipped only when
   `git ls-tree --name-only "$BASE" buf.yaml` succeeds and prints nothing.
5. Vulnerability scan: `T govulncheck ./...`
6. Tests: `go test -race -count=1 -p 1 -v ./...` — `test/e2e` and `test/compose`, which builds
   `$IMAGE:$GITHUB_SHA` and runs the stack from it.
7. Coverage: `go tool covdata textfmt -i=.testout/covdata -o=.testout/profile`, then
   `go tool cover -func=.testout/profile | awk '$1=="total:" {found=1; if ($3+0 < 80) exit 1} END {if (!found) exit 1}'`
8. Specs: `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
9. Secrets: `go tool -modfile=tools/gitleaks/go.mod gitleaks git .`
10. Publish, only for a push to `refs/heads/master`: `docker/login-action` v4.8.0 to `ghcr.io` with `GITHUB_TOKEN`,
    then `docker tag "$IMAGE:$GITHUB_SHA" "$IMAGE:latest"` and `docker push` of both tags.

The published image is the very image the stack test ran; nothing is rebuilt.

**Job `deploy`** is D-15.

Repository settings changed once, by hand, as part of this change: secret scanning and push protection enabled; the
`duq` container package made public after its first publication; a repository ruleset on `master` that blocks force
pushes and branch deletion; an environment `production` restricted to the branch `master` that holds the deployment
secrets (D-15).

Whether a test was written before its code is checked where `AGENTS.md` already puts it: by the reviewer of the
diff. The pipeline has no program for it.

### D-12 Static rules

`.golangci.yml`: configuration `version: "2"`; formatter `gofmt`; `linters.default: none` with the list below;
`linters.exclusions.paths: ['^internal/gen/']`.

| Linter | Setting | Rule it enforces |
|---|---|---|
| `errcheck` | `check-blank: true`, `check-type-assertions: true` | No dropped or blank-assigned error |
| `govet`, `ineffassign`, `staticcheck`, `unused` | defaults | The standard set; `unused` is the dead-code check |
| `errorlint` | defaults | Errors compared with `errors.Is` / `errors.As` |
| `forbidigo` | `analyze-types: true`; the patterns and the exclusion rule below the table | No sleep or polling timer; no stray output; exit only from entry files; no skipped test |
| `depguard` | one rule per module boundary below | Module boundaries |
| `godox` | keywords `TODO`, `FIXME` | No TODO notes |
| `gocritic` | `disable-all: true`, `enabled-checks: [commentedOutCode]` | No commented-out code |
| `nolintlint` | `require-explanation: true`, `require-specific: true` | No silent linter escape |
| `gosec` | `excludes: [G204, G304, G702, G703, G704]` | Security defects |

The `forbidigo` patterns, and its one exclusion rule (`path`, `linters: [forbidigo]`, `text`):

```
^time\.(Sleep|Tick|NewTicker|After|NewTimer|AfterFunc)$
^fmt\.Print(f|ln)?$
^print(ln)?$
^log\.
^os\.Exit$
^testing\.Short$
^testing\.(T|B|F|TB)\.Skip(f|Now)?$

path: ^(cmd/[^/]+/main|test/e2e/main_test|test/e2e/fakesystemctl/main)\.go$
text: os\.Exit
```

Module boundaries (`depguard`): `internal/core` does not import `internal/node`; `internal/node` does not import
`internal/core`; `internal/bus` and `internal/version` import neither; `github.com/jackc/pgx/v5` and the packages
below it are imported only in `internal/core`, `test/e2e`, and `test/compose`.

The five excluded `gosec` rules report what these programs exist to do: G204 and G702 — a subprocess with variable
arguments (`systemctl` in the installer; `go`, `git`, and `docker` in tests); G304 and G703 — a file path taken from
input (the installer's flags); G704 — a request to an address taken from configuration (`duq healthcheck`). One
escape is foreseen: `//nolint:gosec // <reason>` on the `http.Server` in `internal/core` (G112, no
`ReadHeaderTimeout`: the port is published on loopback only; the timeout arrives, named, with the first public
endpoint). Any other finding the implementer cannot fix in the code is a "stop and report" case of `AGENTS.md`.

Not added now: Semgrep rules, a check that actions and images stay pinned, automatic dependency updates. Each is a
separate change.

### D-13 Mechanisms that run on a timer or hold a queue

None is ours. Each of the following belongs to a tool or library, stays at its default unless a value is given here,
and is accepted as is:

| Owner | Mechanism |
|---|---|
| Docker | The stop grace period; container healthchecks (`interval: 2s`, `timeout: 5s`, `retries: 30`, set in `compose.yaml`); `restart: unless-stopped`; the wait of `docker compose up --wait`; log rotation (`max-size`, `max-file`) |
| `nats.go` | Dial timeout, reconnect loop and its wait, ping interval, reconnect buffer, `Flush` timeout |
| `pgxpool` | Pool size, connection health-check period, connection lifetimes |
| systemd | `Restart=always` with the default restart delay and start-rate limit; the wait for `READY=1`; the default stop timeout |
| testcontainers | Container readiness wait strategies (`postgres.BasicWaitStrategies()`, the `nats` module default); its reaper container |
| Go `net/http` | The wait inside `Server.Shutdown` for connections to become idle; the retry pause of `Serve` after a failed `Accept` |
| `curl`, `ssh`, `git` | Their default connection timeouts |
| Go | The default `go test` timeout of ten minutes per package |
| GitHub | The deployment concurrency queue (D-15); the job time limit |

### D-14 Document updates in this change

`AGENTS.md` and `docs/architecture.md` are updated in task 1.1, before any code; `README.md` is written in task 5.1.

- `AGENTS.md`:
  - `Commands` becomes exactly this block:
    ```
    go build ./...                                                     # compile and type-check
    go tool -modfile=tools/deps/go.mod golangci-lint run               # lint, format, architecture rules
    go tool -modfile=tools/deps/go.mod buf lint
    go tool -modfile=tools/deps/go.mod buf generate                    # after any change under proto/
    go tool -modfile=tools/deps/go.mod govulncheck ./...
    go tool -modfile=tools/gitleaks/go.mod gitleaks git .
    go test -race -count=1 -p 1 ./...                                  # all tests; needs Docker and gcc
    npx --yes @fission-ai/openspec@2.4.1 validate --all --strict
    docker compose up -d --wait                                        # run the stack from .env
    ```
  - `Repository structure` gains the rows of D-1.
  - `Workflow`, step 3, gains: "A test is named after its scenario: `Test` plus the scenario title in CamelCase."
  - `Workflow`, last paragraph, becomes: "A change must leave an implementer with no open question. Its spec delta
    states what the user observes; its proposal states what is stored (every table, with the reason it exists) and
    what is deliberately absent; its design names every mechanism. Every requirement has at least one scenario.
    Scenario titles are unique; a scenario is executed by a Go test named after it, or, when its title starts with
    `Pipeline:`, by a pipeline run."
  - In **Stop and report** and **Never**, "a mechanism the spec does not name" and "that the spec does not list"
    become "…the change does not name" and "…the change does not list".
  - Boundary "Use `sleep`, a polling loop, or an artificial pause in code, tests, or infrastructure" gains: "A timer
    that belongs to a tool or library is allowed only when the change's design lists it."
  - Boundary "Add a setup step outside `docker compose up` and one `.env` file" becomes "Add a setup step beyond
    `docker compose up`, the two node install commands of `README.md`, and one `.env` file".
  - Boundaries, **Always**, gain: "Declare every bus message in `proto/` and send it through `internal/bus` (A-16)."
    and "Pin every GitHub Action by commit hash and every container image by digest."
- `docs/architecture.md`:
  - `Stack`, Checks: `golangci-lint` (includes `gofmt` and `go vet`), `buf lint` and `buf breaking`, `govulncheck`,
    `go test -race` with an 80 percent coverage minimum, `openspec validate --strict`, `gitleaks`. `Stack` gains the
    row "Messages: Protobuf, checked by Buf".
  - A-9: the sentence "No deploy scripts and no generated manifests." becomes "No deploy scripts and no generated
    manifests: the only deployment logic is the fixed list of commands in the pipeline's deployment job, which every
    green push to `master` runs. The node is installed on the host by two commands: `docker compose cp` of
    `duq-node` from the `duq` service, then `duq-node install`."
  - A-10 gains: "The node's service unit reads the same file."
  - New rule **A-16**: "Every message on the bus is a Protobuf message declared under `proto/` in a versioned
    package, and every request carries the header `Duq-Request-Id`. A failed reply carries the header `Duq-Error`.
    A change that breaks a published message fails the pipeline."
- `README.md` (new): one paragraph on what Duq is; the status line "early development"; prerequisites (Docker; for
  development also Go and gcc); quick start — copy `.env.example` to `.env` and edit it,
  `docker compose up -d --wait`, the two node commands of D-8 (run after the stack is up), two `curl` checks;
  upgrade — `git pull`, `docker compose pull`, `docker compose up -d --wait`, node upgrade of D-8.

The status of `foundation` in `docs/capabilities.md` changes to `done` when the change is archived, not before.

### D-15 Deployment

**Job `deploy`**, `needs: check`, only for a push to `refs/heads/master` of the repository `duq-ecosystem/duq`,
`environment: production`, `permissions: {contents: read}`,
`concurrency: {group: deploy-production, cancel-in-progress: false}`.

Secrets of the environment `production` (values live only in GitHub and on the server; none is in the repository):

| Secret | Meaning |
|---|---|
| `DEPLOY_HOST` | Server address |
| `DEPLOY_KNOWN_HOSTS` | The server's SSH host key line; the client refuses any other key |
| `DEPLOY_SSH_KEY` | Private key of a key pair made for deployment only |
| `DEPLOY_PATH` | Absolute path of the repository checkout on the server; letters, digits, `/`, `_`, `.`, `-` only |

Steps:

1. `actions/checkout` with `fetch-depth: 0`; then `git fetch origin master`. When `git rev-parse origin/master`
   differs from `$GITHUB_SHA`, the job writes `superseded by a newer push` and ends green without deploying: a
   newer run deploys the newer commit, and an older image must never replace it.
2. Write the key and `known_hosts` to files with mode 0600 under `$RUNNER_TEMP`.
3. Run, with the secrets in the step's environment:

   ```
   ssh -o StrictHostKeyChecking=yes -o UserKnownHostsFile="$RUNNER_TEMP/known_hosts" -i "$RUNNER_TEMP/key" \
     "root@$DEPLOY_HOST" bash -s -- "$GITHUB_SHA" "$DEPLOY_PATH" <<'EOF'
   set -eu
   H=$1
   cd "$2"
   git fetch origin
   git merge --ff-only "$H"
   set -a; . ./.env; set +a
   export DUQ_IMAGE="${DUQ_IMAGE%:*}:$H"
   docker compose pull
   docker compose up -d --wait
   docker compose cp duq:/usr/local/bin/duq-node /usr/local/bin/duq-node
   systemctl restart duq-node
   curl -fsS "http://127.0.0.1:${DUQ_HTTP_PORT}/health" | grep -F "\"version\":\"$H\""
   curl -fsS "http://127.0.0.1:${DUQ_HTTP_PORT}/nodes/${DUQ_NODE_NAME}" | grep -F "\"version\":\"$H\""
   EOF
   ```

No step waits or probes: `docker compose up --wait` returns when the stack is healthy, and `systemctl restart`
returns when the node is ready (D-8). The image is named by its hash, so the deployed image is the one this run
tested, whatever `latest` points to. The server's `.env` keeps `DUQ_IMAGE=…:latest` for manual starts.

One-time server preparation (tasks 6.2 and 6.4): the deployment public key in root's `authorized_keys` with the
option `restrict`; the checkout made by root; the `.env`; the first `duq-node install`.

Alternatives rejected: a self-hosted runner on the server (a second long-lived process with repository access on the
production machine); the server watching the registry for a new image (polling); deployment by the node itself
(belongs to the self-development capability, which does not exist yet).

## Risks / Trade-offs

- The deployment key gives root on the production server to whoever can push to `master`. Mitigation: only the
  owner's credentials can push; the environment is restricted to `master`; pull requests get no secrets; the key is
  used for nothing else and can be revoked by deleting one line on the server.
- The bus has no authentication and is published on `127.0.0.1` only → a node on another machine cannot connect yet;
  any local user of the server can. Accepted until the `nodes` capability, which adds authentication.
- A failed deployment leaves the server on the new image with a red run; there is no automatic rollback. Rollback is
  the Migration Plan below.
- A deployment whose node never becomes ready holds the job until GitHub's job time limit. Accepted: the run is red
  and names the step.
- The first image publication creates a private package → the first deployment fails to pull until the package is
  made public (task 6.3).
- A lookup of a node that is subscribed but never replies lasts until the HTTP client gives up. Accepted: the only
  responder is our own node, which always replies; a time limit arrives with the first capability that needs one.
- Five `gosec` rules are off (D-12). Accepted: they describe the purpose of these programs.

## Migration Plan

First deployment: tasks 6.2 to 6.5, then every push deploys itself. Rollback: on the server run
`DUQ_IMAGE=ghcr.io/duq-ecosystem/duq:<previous hash> docker compose up -d --wait`, then the node upgrade of D-8;
there is no data to migrate.

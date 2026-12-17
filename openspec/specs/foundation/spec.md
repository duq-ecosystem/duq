# foundation Specification

## Purpose

The processes of Duq start from one command and one configuration file, report their own state, reach each other over
the bus by a versioned message contract, and every change to the repository is checked, published, and deployed by
one pipeline.

Scenario titles are unique. A scenario is verified on the production installation against the real services before
its change is archived; a scenario whose title starts with `Pipeline:` is verified by the pipeline run that deploys
it.

## Requirements

### Requirement: Stack starts with one command
With Docker installed and a `.env` file that sets every variable listed in `.env.example`, the command
`docker compose up -d --wait` SHALL start Postgres, NATS, and the core, and SHALL return exit code 0 only after all
three report healthy. The core's HTTP port SHALL be published on `127.0.0.1:${DUQ_HTTP_PORT}` and the NATS client port
on `127.0.0.1:${DUQ_NATS_PORT}`, on no other host address. Postgres SHALL NOT be published on the host.

#### Scenario: Stack starts from the example configuration
- **GIVEN** the install directory of the production server, whose `.env` the install command made from
  `.env.example`, naming the image of the commit `H`
- **WHEN** `docker compose up -d --wait` is run there, and the node is running
- **THEN** the command exits with code 0
- **AND** `GET /health` returns 200 with `version` equal to `H`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with `version` equal to `H`
- **AND** `docker compose ps --format json` shows the core's and the NATS published ports bound to `127.0.0.1` only,
  and no published port for Postgres
- **AND** a text message of the owner in Telegram is answered
- **AND** after `docker compose exec duq duq login`, a text message of the owner is answered, also after
  `docker compose down` followed by `docker compose up -d --wait`

#### Scenario: Stack refuses a missing variable
- **GIVEN** an environment file that equals `.env.example` without `DUQ_POSTGRES_PASSWORD`
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code and its output names `DUQ_POSTGRES_PASSWORD`
- **AND** no container of the project exists

### Requirement: Container logs are bounded
Every service in `compose.yaml` SHALL write its log through the `json-file` driver with `max-size` 10m and `max-file`
5, so that the logs of one container never exceed 50 MB on disk.

#### Scenario: Container log limits are applied
- **GIVEN** the running stack of scenario "Stack starts from the example configuration"
- **WHEN** `docker inspect` is run on each of its three containers
- **THEN** each reports log driver `json-file` with `max-size` equal to `10m` and `max-file` equal to `5`

### Requirement: Programs carry their build revision
`duq` and `duq-node` SHALL carry a build revision set at build time. A program built without a revision SHALL write
`<program>: built without a revision` to standard error and exit with code 1, whatever its arguments.

#### Scenario: Core built without a revision
- **GIVEN** `duq` built with no revision
- **WHEN** it is started with a valid configuration
- **THEN** it exits with code 1
- **AND** standard error is `duq: built without a revision`

#### Scenario: Node built without a revision
- **GIVEN** `duq-node` built with no revision
- **WHEN** it is started with a valid configuration
- **THEN** it exits with code 1
- **AND** standard error is `duq-node: built without a revision`

### Requirement: Unknown command-line arguments are rejected
`duq` SHALL accept no arguments, the single argument `healthcheck`, or the single argument `login`. `duq-node` SHALL
accept no arguments or the subcommand `install` with its flags. Given another first argument, the program SHALL write
`<program>: unknown command: <first argument>` to standard error and exit with code 1. Given an argument after
`healthcheck`, after `login`, or after the flags of `install`, it SHALL write
`<program>: unexpected argument: <argument>` and exit with code 1.

#### Scenario: Unknown core subcommand
- **WHEN** `duq frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq: unknown command: frobnicate`

#### Scenario: Unknown node subcommand
- **WHEN** `duq-node frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq-node: unknown command: frobnicate`

#### Scenario: Extra argument after healthcheck
- **WHEN** `duq healthcheck extra` is run
- **THEN** the exit code is 1 and standard error is `duq: unexpected argument: extra`

### Requirement: Core reads its configuration from the environment
The core SHALL read `DUQ_HTTP_ADDR`, `DUQ_POSTGRES_DSN`, and `DUQ_NATS_URL` from its environment at start. If one of
them is absent, empty, or cannot be parsed, or the HTTP address cannot be listened on, the core SHALL write one line
`duq: <error>` to standard error, where the error names the variable, and exit with code 1.

#### Scenario: Core variable absent
- **GIVEN** an environment without `DUQ_NATS_URL`
- **WHEN** the core is started
- **THEN** it exits with code 1
- **AND** standard error is one line that starts with `duq: ` and contains `DUQ_NATS_URL`

#### Scenario: Unparseable database address
- **GIVEN** `DUQ_POSTGRES_DSN` set to `not a dsn`
- **WHEN** the core is started
- **THEN** it exits with code 1
- **AND** standard error contains `DUQ_POSTGRES_DSN`

#### Scenario: Unparseable bus address
- **GIVEN** `DUQ_NATS_URL` set to `://`
- **WHEN** the core is started
- **THEN** it exits with code 1
- **AND** standard error contains `DUQ_NATS_URL`

#### Scenario: Address already in use
- **GIVEN** `DUQ_HTTP_ADDR` set to an address another process listens on
- **WHEN** the core is started
- **THEN** it exits with code 1
- **AND** standard error contains `DUQ_HTTP_ADDR`

### Requirement: Core announces readiness
The core SHALL start the bus connection and create the database pool before it opens the HTTP port. Once it accepts
HTTP connections it SHALL write to standard output one JSON line with `"msg":"listening"` and a field `addr` holding
the actual `host:port` it listens on. When `DUQ_HTTP_ADDR` has port 0, `addr` SHALL hold the port the operating system
assigned.

#### Scenario: Core writes the listening line
- **GIVEN** a valid configuration with `DUQ_HTTP_ADDR=127.0.0.1:0`
- **WHEN** the core is started
- **THEN** standard output contains a JSON line with `msg` equal to `listening` and `addr` equal to `127.0.0.1:<port>`
- **AND** an HTTP request to that `addr` is answered

### Requirement: Core reports health
`GET /health` SHALL return, with content type `application/json`, a JSON object with exactly three fields: `version`
(the build revision), `postgres`, and `nats` (booleans). `postgres` is true when a ping to Postgres made for this
request succeeds. `nats` is true when the bus connection is established at the moment of the request. The status SHALL
be 200 when both are true and 503 otherwise. The result SHALL NOT be cached.

#### Scenario: Health with both dependencies reachable
- **GIVEN** the core built with revision `R`, started with a reachable Postgres and a reachable NATS
- **WHEN** a client requests `GET /health`
- **THEN** the status is 200 and the body is the JSON object `{"version":"R","postgres":true,"nats":true}`

#### Scenario: Health with Postgres unreachable
- **GIVEN** a running core with a reachable NATS, whose Postgres became unreachable after the core started
- **WHEN** a client requests `GET /health`
- **THEN** the status is 503, `postgres` is false, and `nats` is true

#### Scenario: Health with the bus unreachable
- **GIVEN** the core started with `DUQ_NATS_URL` pointing to a closed port and a reachable Postgres
- **WHEN** a client requests `GET /health`
- **THEN** the core has written the `listening` line, the status is 503, `postgres` is true, and `nats` is false

### Requirement: Every HTTP request has an identifier
For every HTTP request the core SHALL generate a request identifier of 32 lowercase hexadecimal characters and return
it in the response header `X-Request-Id`. Before the response is sent it SHALL write to standard output one JSON line
with `"msg":"http request"` and the fields `request_id`, `method`, `path`, and `status` (200 when the handler set
none), except for a `GET /health` answered with 200, which SHALL write no line. An `X-Request-Id` header sent by the
client SHALL be ignored.

#### Scenario: Request identifier is returned and logged
- **GIVEN** a running core and no node named `ghost`
- **WHEN** a client requests `GET /nodes/ghost` with the header `X-Request-Id: client-value`
- **THEN** the response header `X-Request-Id` matches `^[0-9a-f]{32}$`
- **AND** standard output contains a JSON line with `msg` equal to `http request`, `request_id` equal to that header,
  `method` equal to `GET`, `path` equal to `/nodes/ghost`, and `status` equal to the response status

#### Scenario: Healthy health request is not logged
- **GIVEN** a running core with both dependencies reachable
- **WHEN** a client requests `GET /health` and gets 200, and then requests `GET /nodes/ghost`
- **THEN** the first `http request` line on standard output has `path` equal to `/nodes/ghost`

#### Scenario: Failed health request is logged
- **GIVEN** a core that was started and whose Postgres then became unreachable
- **WHEN** a client requests `GET /health`
- **THEN** standard output contains a JSON line with `msg` equal to `http request`, `path` equal to `/health`, and
  `status` equal to 503

### Requirement: Core checks itself from the command line
`duq healthcheck` SHALL read `DUQ_HTTP_ADDR` only, send `GET /health` to that port on the address's host (on
`localhost` when the host part is empty), and exit with code 0 when the status is 200 and with code 1 otherwise. It
SHALL print nothing on success and one line `duq: <cause>` to standard error on failure.

#### Scenario: Healthcheck of a healthy core
- **GIVEN** a running core whose `GET /health` returns 200
- **WHEN** `duq healthcheck` is run with `DUQ_HTTP_ADDR` set to the `addr` of the core's `listening` line
- **THEN** it exits with code 0 and prints nothing

#### Scenario: Healthcheck of an unhealthy core
- **GIVEN** a running core whose Postgres became unreachable after the core started
- **WHEN** `duq healthcheck` is run with `DUQ_HTTP_ADDR` set to the `addr` of the core's `listening` line
- **THEN** it exits with code 1
- **AND** standard error is `duq: health status 503`

#### Scenario: Healthcheck with nothing listening
- **WHEN** `duq healthcheck` is run with `DUQ_HTTP_ADDR` pointing to a closed port
- **THEN** it exits with code 1
- **AND** standard error is one line that starts with `duq: ` and contains that port

### Requirement: Processes stay up while the bus is unreachable
The core and the node SHALL NOT exit because the bus is unreachable, at start or later. Each keeps trying to connect
for as long as it runs, with no limit on the number of attempts.

#### Scenario: Node connects when the bus appears
- **GIVEN** a node started with `DUQ_NODE_NATS_URL` pointing to a closed port
- **WHEN** a NATS server starts listening on that port
- **THEN** the node writes the `ready` line

### Requirement: Bus messages follow one contract
Every message on the bus SHALL be the binary encoding of a Protobuf message declared under `proto/` in a package whose
last element is a version (`duq.node.v1`). Every request SHALL carry a non-empty header `Duq-Request-Id`. A responder
that cannot serve a request SHALL reply with an empty payload and the header `Duq-Error` holding the cause. Subjects
SHALL have the form `duq.<domain>.<...>`, with every element matching `[a-z0-9-]+`.

#### Scenario: Request without an identifier is refused
- **GIVEN** a node named `alpha` that has written the `ready` line
- **WHEN** a bus client sends to `duq.node.alpha.info` a valid `duq.node.v1.InfoRequest` without `Duq-Request-Id`
- **THEN** the reply has an empty payload and the header `Duq-Error` equal to `missing Duq-Request-Id`

#### Scenario: Undecodable request is refused
- **GIVEN** a node named `alpha` that has written the `ready` line
- **WHEN** a bus client sends to `duq.node.alpha.info` the bytes `0xFF 0xFF` with `Duq-Request-Id: 0123`
- **THEN** the reply has an empty payload and a header `Duq-Error` that starts with
  `cannot decode duq.node.v1.InfoRequest`

### Requirement: The message contract is checked by tools
The pipeline SHALL fail when a file under `proto/` violates the Buf `STANDARD` lint rules, when deleting
`internal/gen` and generating it again leaves any difference in the working tree, or when a change breaks a message
present in the base commit (Buf `FILE` breaking rules), skipped only when the base commit has no directory `proto`.
A message is retired only by deleting its file and naming it in `proto/buf.yaml` under `FILE_NO_DELETE`.

#### Scenario: Pipeline: generated code is current
- **WHEN** the pipeline deletes `internal/gen` and runs code generation
- **THEN** `git status --porcelain` prints nothing

#### Scenario: Pipeline: contract passes lint and compatibility
- **WHEN** the pipeline runs Buf lint and, when the base commit has the directory `proto`, the Buf breaking check
- **THEN** both exit with code 0

### Requirement: Node reads its configuration from the environment
The node SHALL read `DUQ_NODE_NAME` and `DUQ_NODE_NATS_URL` from its environment at start. If one of them is absent,
empty, or cannot be parsed, or `DUQ_NODE_NAME` does not match `^[a-z0-9]+(-[a-z0-9]+)*$`, the node SHALL write one
line `duq-node: <error>` to standard error, where the error names the variable, and exit with code 1.

#### Scenario: Node name with a forbidden character
- **GIVEN** `DUQ_NODE_NAME=my.node`
- **WHEN** the node is started
- **THEN** it exits with code 1
- **AND** standard error is one line that starts with `duq-node: ` and contains `DUQ_NODE_NAME`

#### Scenario: Node variable absent
- **GIVEN** an environment without `DUQ_NODE_NATS_URL`
- **WHEN** the node is started
- **THEN** it exits with code 1
- **AND** standard error contains `DUQ_NODE_NATS_URL`

### Requirement: Node answers information requests
The node SHALL subscribe to `duq.node.<name>.info` and answer every valid `duq.node.v1.InfoRequest` with a
`duq.node.v1.InfoResponse` holding its name and build revision, after writing one JSON line with
`"msg":"info request"` and the field `request_id`. Each time its bus connection is established and the server has
confirmed the subscription, the node SHALL write to standard output one JSON line with `"msg":"ready"` and a field
`name`.

#### Scenario: Node answers an information request
- **GIVEN** a node built with revision `R`, started with `DUQ_NODE_NAME=alpha`, that has written the `ready` line
- **WHEN** a bus client sends to `duq.node.alpha.info` an `InfoRequest` with the header `Duq-Request-Id: 0123`
- **THEN** the reply decodes as `InfoResponse` with `name` equal to `alpha` and `version` equal to `R`, and has no
  `Duq-Error` header
- **AND** the node's standard output contains a JSON line with `msg` equal to `info request` and `request_id` equal
  to `0123`

### Requirement: Node reports readiness to the service manager
When the environment variable `NOTIFY_SOCKET` is set, the node SHALL send the datagram `READY=1` to the Unix socket
it names, once, immediately before it writes its first `ready` line; if sending fails, the node SHALL write
`duq-node: <error>` to standard error and exit with code 1. When the variable is not set, the node SHALL send nothing.

#### Scenario: Node sends the readiness datagram
- **GIVEN** the node installed as the service `duq-node` by `duq-node install` and a reachable bus
- **WHEN** `systemctl restart duq-node` is run
- **THEN** the command returns once the node has written its `ready` line, and `systemctl is-active duq-node` prints
  `active`

#### Scenario: Node fails when the readiness socket is missing
- **GIVEN** a node started with `NOTIFY_SOCKET` set to a path where no socket exists and a reachable bus
- **WHEN** the node connects to the bus
- **THEN** it exits with code 1 without writing a `ready` line, and standard error starts with `duq-node: `

### Requirement: Core looks up a node over the bus
`GET /nodes/{name}` SHALL check, in this order: `name` against the node name pattern (400 on mismatch); the bus
connection (503 when not established); then send one `InfoRequest` to `duq.node.<name>.info` with `Duq-Request-Id`
equal to the HTTP request's identifier. On an `InfoResponse` it SHALL return 200 with the body
`{"name":"<name>","version":"<version>"}`, both taken from the reply. The request has no timeout of its own. The
core stores nothing about nodes.

#### Scenario: Lookup of a connected node
- **GIVEN** the core and a node named `alpha` built with revision `R`, both connected to the same bus
- **WHEN** a client requests `GET /nodes/alpha`
- **THEN** the status is 200 and the body is the JSON object `{"name":"alpha","version":"R"}`
- **AND** the node's standard output contains a JSON line with `msg` equal to `info request` and `request_id` equal
  to the response header `X-Request-Id`

#### Scenario: Lookup with an invalid name
- **GIVEN** the core started with `DUQ_NATS_URL` pointing to a closed port
- **WHEN** a client requests `GET /nodes/Alpha.1`
- **THEN** the status is 400, the content type is `application/json`, and the body is the JSON object
  `{"error":"invalid node name"}`

#### Scenario: Lookup while the bus is not connected
- **GIVEN** the core started with `DUQ_NATS_URL` pointing to a closed port
- **WHEN** a client requests `GET /nodes/alpha`
- **THEN** the status is 503 and the body is the JSON object `{"error":"bus not connected"}`

### Requirement: Node lookup reports failures
`GET /nodes/{name}` SHALL return 404 when no node is subscribed to the subject, 502 when the reply carries a
`Duq-Error` header or does not decode as `InfoResponse`, and 503 on any other bus error. Every response to
`GET /nodes/{name}` SHALL have content type `application/json`; a response with a status other than 200 SHALL have the body
`{"error":"<text>"}` with the text given in the scenarios.

#### Scenario: Lookup of an absent node
- **GIVEN** the core connected to the bus and no node named `beta`
- **WHEN** a client requests `GET /nodes/beta`
- **THEN** the status is 404, the content type is `application/json`, and the body is the JSON object
  `{"error":"node not found"}`

#### Scenario: Lookup of a node that replies with an error
- **GIVEN** the core connected to the bus and a test responder on `duq.node.gamma.info` that replies with the header
  `Duq-Error: boom` and an empty payload
- **WHEN** a client requests `GET /nodes/gamma`
- **THEN** the status is 502 and the body is the JSON object `{"error":"node error: boom"}`

#### Scenario: Lookup of a node that replies with garbage
- **GIVEN** the core connected to the bus and a test responder on `duq.node.delta.info` that replies with the bytes
  `0xFF 0xFF`
- **WHEN** a client requests `GET /nodes/delta`
- **THEN** the status is 502 and the body is a JSON object whose single field `error` starts with
  `invalid node reply`

### Requirement: Processes stop on a termination signal
On `SIGTERM` or `SIGINT` the core SHALL stop accepting HTTP connections, cancel the requests in progress, close its
bus and database connections, and exit with code 0. On the same signals the node SHALL close its bus connection and
exit with code 0.

#### Scenario: Core stops on SIGTERM
- **GIVEN** a running core that has written the `listening` line
- **WHEN** it receives `SIGTERM`
- **THEN** it exits with code 0

#### Scenario: Node stops on SIGTERM
- **GIVEN** a running node that has written the `ready` line
- **WHEN** it receives `SIGTERM`
- **THEN** it exits with code 0

### Requirement: Node installs itself as a host service
`duq-node install --env-file <absolute path>` SHALL write the systemd unit `duq-node.service` (mode 0644, replacing
an existing one) into `/etc/systemd/system` or the directory given by `--unit-dir`, then run `systemctl` with
`daemon-reload`, `enable duq-node`, and `restart duq-node`. The unit SHALL run the executable that ran `install` as
user `root`, with the given environment file, start at boot, restart whenever the node exits, and count as started
only when the node reports readiness.

#### Scenario: Node installs its service
- **GIVEN** an existing environment file at an absolute path, an empty unit directory, and a `systemctl` that succeeds
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir>` is run
- **THEN** `<dir>/duq-node.service` exists with `ExecStart` equal to the path of the executable that was run,
  `EnvironmentFile` equal to `<path>`, `User=root`, `Type=notify`, `NotifyAccess=main`, `TimeoutStartSec=infinity`,
  `Restart=always`, and `WantedBy=multi-user.target`
- **AND** `systemctl` was called with `daemon-reload`, then `enable duq-node`, then `restart duq-node`
- **AND** the exit code is 0

### Requirement: Node install fails loudly
`duq-node install` SHALL exit with code 1 and end standard error with one line `duq-node: <cause>`, without calling
`systemctl`, when `--env-file` is absent, relative, or not a regular file, when a flag is unknown, when an argument
follows the flags, or when the unit cannot be written; a failed write leaves no file behind. When a `systemctl` call
fails it SHALL do the same after passing on that call's standard error; the cause holds the call's arguments, and
no later call is made.

#### Scenario: Install with a relative path
- **WHEN** `duq-node install --env-file .env --unit-dir <dir>` is run
- **THEN** the exit code is 1, no unit file is written, and `systemctl` is not called
- **AND** standard error is `duq-node: --env-file must be an absolute path: .env`

#### Scenario: Install with a missing environment file
- **WHEN** `duq-node install --env-file /nonexistent/.env --unit-dir <dir>` is run
- **THEN** the exit code is 1, no unit file is written, and `systemctl` is not called
- **AND** standard error is `duq-node: --env-file is not a regular file: /nonexistent/.env`

#### Scenario: Install without the flag
- **WHEN** `duq-node install` is run with no flags
- **THEN** the exit code is 1 and standard error is `duq-node: --env-file is required`

#### Scenario: Install with an unknown flag
- **WHEN** `duq-node install --bogus` is run
- **THEN** the exit code is 1 and standard error is `duq-node: flag provided but not defined: -bogus`

#### Scenario: Install with an extra argument
- **GIVEN** an existing environment file at an absolute path
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir> extra` is run
- **THEN** the exit code is 1, standard error is `duq-node: unexpected argument: extra`, and no unit file is written

#### Scenario: Install into a missing unit directory
- **GIVEN** an existing environment file at an absolute path
- **WHEN** `duq-node install --env-file <path> --unit-dir /nonexistent-dir` is run
- **THEN** the exit code is 1, standard error contains `/nonexistent-dir`, and `systemctl` is not called

#### Scenario: Install when the unit cannot replace its target
- **GIVEN** an existing environment file at an absolute path and a unit directory that holds only a non-empty
  directory named `duq-node.service`
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir>` is run
- **THEN** the exit code is 1, standard error starts with `duq-node: `, and `systemctl` is not called
- **AND** the unit directory still holds only the directory `duq-node.service`

#### Scenario: Install when systemctl fails
- **GIVEN** a machine on which `systemctl daemon-reload` fails
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir>` is run
- **THEN** the exit code is 1 and no `systemctl` call follows the failed one
- **AND** standard error is the standard error of the failed call followed by the line
  `duq-node: systemctl daemon-reload: <exit status>`

### Requirement: Every change is checked by one pipeline
On every push to `master` and every pull request the pipeline SHALL run on a clean GitHub-hosted runner: the linter;
the message contract checks; the vulnerability scan; all tests under the race detector; strict OpenSpec validation; a
secret scan of the git history. It SHALL fail when any of them fails and SHALL NOT call a model provider or
Telegram.

#### Scenario: Pipeline: passing push is green
- **WHEN** a commit that satisfies every check is pushed to `master`
- **THEN** the pipeline run is green and its log shows each check executed

### Requirement: Linter enforces the project rules
The linter configuration SHALL report: a call that sleeps or starts a timer (`time.Sleep`, `Tick`, `NewTicker`,
`After`, `NewTimer`, `AfterFunc`); `fmt.Print*`, `print`, `println`, and package `log`; `os.Exit` outside `main.go`
files and `TestMain`; a dropped error; a skipped test; a `TODO` or `FIXME` comment; commented-out code; unused code;
a `//nolint` without a linter name and a reason; an import that rule `A-3` of `docs/architecture.md` forbids.

#### Scenario: Pipeline: repository passes the linter
- **WHEN** the pipeline runs the linter on the repository with the project configuration
- **THEN** it reports nothing and exits with code 0

### Requirement: Known vulnerabilities fail the pipeline
The pipeline SHALL run `govulncheck` over all packages and fail when it reports a vulnerability that the code
reaches.

#### Scenario: Pipeline: no reachable vulnerability
- **WHEN** the pipeline runs `govulncheck ./...`
- **THEN** it exits with code 0

### Requirement: Image is published from master
After every check passes on a push to `master`, the pipeline SHALL push the image it built before the tests to
`ghcr.io/duq-ecosystem/duq` under one tag, the full commit hash. The image SHALL contain both programs,
`/usr/local/bin/duq` and `/usr/local/bin/duq-node`, built for `linux/amd64` with the commit hash as their revision.
Nothing SHALL be pushed from a pull request or from a run with a failed check. Only a release SHALL move the tag
`latest`.

#### Scenario: Pipeline: push to master publishes the image
- **WHEN** a commit with hash `H` is pushed to `master` and its checks pass
- **THEN** `ghcr.io/duq-ecosystem/duq:H` can be pulled without credentials

### Requirement: Master is deployed and verified
After the image of commit `H` is published, and only while `H` is the head of `master`, the pipeline SHALL deploy it
to the production server by running `duq deploy H` there, and SHALL verify there that `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` return 200 with `version` equal to `H`. The
deployment SHALL be the last step of the job that checks and publishes `H`. The run SHALL fail when a step or a
verification fails. Deployments SHALL NOT overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** a commit with hash `H` is pushed to `master`, its checks pass, and it is still the head of `master`
- **THEN** the run's deployment step is green
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`

#### Scenario: Pipeline: deployment key runs nothing but a deployment
- **WHEN** the deployment step connects to the production server with the deployment key and asks for the command `id`
- **THEN** the connection ends with a non-zero exit code and standard error equal to `duq: not a commit hash`

### Requirement: Deployment takes a commit of master only
`duq deploy <hash>` SHALL write `duq: not a commit hash` to standard error and exit with code 2, changing nothing,
unless its only argument is 40 lowercase hexadecimal characters. It SHALL exit with a non-zero code, changing nothing
in the install directory, when the image of that commit cannot be pulled: an image is published under a commit hash
only for a commit of `master`.

#### Scenario: Deployment refuses an argument that is not a hash
- **WHEN** `duq deploy 'id; reboot'` is run, and so are `duq deploy` without an argument, with two hashes, with 39
  hexadecimal characters, with 40 uppercase hexadecimal characters, and with `-h`
- **THEN** each exits with 2 and standard error is `duq: not a commit hash`
- **AND** the program's directory is unchanged

#### Scenario: Deployment refuses a commit that is not on master
- **GIVEN** an install directory with `duq` and a `.env` whose `DUQ_IMAGE` is that of `.env.example`
- **WHEN** its `duq deploy` is run with 40 zeros, a hash that is not a commit of `master` and has no published image
- **THEN** it exits with 1, and the last line of standard error is
  `duq: docker pull --quiet ghcr.io/duq-ecosystem/duq:0000000000000000000000000000000000000000: exit status 1`
- **AND** `.env` and `duq` of the install directory are unchanged

### Requirement: Health checks are frequent only at start
Every service in `compose.yaml` SHALL be checked every second during the first 60 seconds after its container starts
and every 30 seconds after that, and SHALL count as unhealthy after 3 consecutive failed checks outside those first
60 seconds.

#### Scenario: Health check timing is applied
- **GIVEN** the stack started by `docker compose up -d --wait`
- **WHEN** the three containers are inspected
- **THEN** each reports a health check with interval 30 s, start period 60 s, start interval 1 s, timeout 5 s, and
  3 retries

### Requirement: The engine runtime is mounted into the core
The file named by `DUQ_ENGINE_RUNTIME`, the executable of the engine runtime on the host, SHALL be mounted read-only
into the core's container, and the runtime's own files SHALL be kept in the volume `engine-data`. When that file does
not exist, `docker compose up -d --wait` SHALL fail.

#### Scenario: Stack refuses a missing runtime
- **GIVEN** an environment file that equals `.env.example` except that `DUQ_ENGINE_RUNTIME` names a file that does
  not exist
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code
- **AND** no container of the core is running

### Requirement: Linter bounds the size of code
Outside test files the linter configuration SHALL report: an interface with more than 5 methods; a function with a
cyclomatic complexity above 12 or a cognitive complexity above 20; a function longer than 60 lines or 40 statements;
a package-level variable that is not an error value.

#### Scenario: Pipeline: repository passes the size bounds
- **WHEN** the pipeline runs the linter on the repository with the project configuration
- **THEN** it reports nothing from the size and global-variable checks

### Requirement: Image is built before the tests
Before the tests the pipeline SHALL build the image of the commit, tagged with the full commit hash. The stack tests
SHALL use that image and build none.

#### Scenario: Pipeline: image is built before the tests
- **WHEN** the pipeline runs on a commit with hash `H`
- **THEN** its log shows the step `Build the image of the commit` building `ghcr.io/duq-ecosystem/duq:H` before the
  step `Tests`

### Requirement: The pipeline runs in a prepared environment
The pipeline SHALL run its checks and tests in the image `ghcr.io/duq-ecosystem/duq-ci`, built by
`build/ci/Dockerfile` from the builder image of `Dockerfile`. It SHALL hold that Go toolchain and use no other; the
tools of `tools/*/go.mod` as binaries; the OpenSpec CLI; the Docker CLI with Compose; and the module and build caches
of this module.

#### Scenario: Pipeline: an ordinary push installs nothing
- **WHEN** a commit that changes none of the inputs of the CI environment image is pushed to `master`
- **THEN** the run's log shows the CI environment image pulled by digest and no download or compilation of a Go
  toolchain, a development tool or the OpenSpec CLI

### Requirement: The CI environment image is named by its inputs
The tag of the CI environment image SHALL be the hash of its inputs: `Dockerfile`, `build/ci/Dockerfile`,
`build/ci/Dockerfile.dockerignore`, `go.mod`, `go.sum`, `tools/*/go.mod` and `tools/*/go.sum`. A run SHALL use the
image by the digest it resolves from that tag. When the registry has no image with that tag, a run of a pull request
SHALL build it, reusing the layers of the cache `ghcr.io/duq-ecosystem/duq-ci-cache`, and use it without pushing it or
writing the cache.

#### Scenario: Pipeline: a pull request that changes the environment builds its own
- **WHEN** a pull request changes an input of the CI environment image
- **THEN** its run builds `ghcr.io/duq-ecosystem/duq-ci:<hash of the inputs>`, loads it, and runs every check in it

#### Scenario: Pipeline: a pull request reads the environment cache
- **WHEN** a run of a pull request builds the CI environment image
- **THEN** the log of its step `Environment` shows the cache `ghcr.io/duq-ecosystem/duq-ci-cache` imported and no
  cache exported

### Requirement: A push to master reaches production within two minutes
The pipeline SHALL be plain sequential steps of one job. A push to `master` SHALL be stopped and fail the moment its
job has run for two minutes, counted from the moment a runner took the job. The pipeline of `master` SHALL NOT build
the CI environment image: a push to `master` whose image does not exist SHALL fail at once and say that the change
goes to a branch first.

#### Scenario: Pipeline: a push to master stays within the limit
- **WHEN** a commit is pushed to `master`
- **THEN** the job, every check, the publication and the deployment included, completes within two minutes

#### Scenario: Pipeline: a push to master without its environment image fails at once
- **WHEN** a commit whose CI environment image does not exist is pushed to `master`
- **THEN** the step `Environment` fails with `the CI environment image of these inputs is not built: push the change to a branch first`

### Requirement: A branch builds the CI environment image
A push to a branch other than `master` that changes an input of the CI environment image SHALL build the image of
those inputs and push it, unless it exists. The build SHALL reuse every layer of the cache
`ghcr.io/duq-ecosystem/duq-ci-cache` whose instruction and inputs are unchanged, and SHALL then write the layers of
every stage of `build/ci/Dockerfile` to that cache.

#### Scenario: Pipeline: a branch that changes a dependency builds the image
- **WHEN** a commit that changes `go.sum` is pushed to a branch other than `master`
- **THEN** the workflow `environment` pushes the image tagged with the hash of the inputs
- **AND** the later push of that change to `master` finds the image and builds none

#### Scenario: Pipeline: a dependency change rebuilds only the last stage
- **WHEN** a commit that changes only `go.mod` and `go.sum` is pushed to a branch other than `master`, after an
  earlier build wrote the cache
- **THEN** the log of the step `Build and push` shows the cache `ghcr.io/duq-ecosystem/duq-ci-cache` imported, every
  step of the stages `dist`, `go`, `tools`, `openspec` and `base` as `CACHED`, and the cache exported to the registry

### Requirement: Upstream images come from the project's registry
Every image of Docker Hub that a build, the stack or the pipeline uses SHALL be named as its copy
`ghcr.io/duq-ecosystem/mirror/<name on Docker Hub>:<tag>@sha256:<digest of the original>`. A push to a branch that
names a copy the registry lacks SHALL make it from Docker Hub with the digest unchanged. A run of the pipeline of
`master` SHALL pull no image from Docker Hub.

#### Scenario: Pipeline: a branch copies an image the registry lacks
- **WHEN** a commit that names a copy the registry lacks is pushed to a branch other than `master`
- **THEN** the workflow `environment` creates the copy, and the copy is found by the digest of the original

#### Scenario: Pipeline: master asks Docker Hub for nothing
- **WHEN** a commit is pushed to `master`
- **THEN** every image its run pulls is of `ghcr.io` or `gcr.io`

#### Scenario: An installation runs the copies
- **WHEN** Duq is installed or upgraded
- **THEN** its Postgres and NATS containers run images of `ghcr.io/duq-ecosystem/mirror`

### Requirement: Deployment installs the commit with its own installer
`duq deploy <hash>` SHALL deploy the commit to the install directory, the directory of the program it runs: it SHALL
pull the image named by `DUQ_IMAGE` of that directory's `.env` with `<hash>` as its tag, replace the directory's `duq`
with the `duq` of that image, run that program's `duq install` for the directory without a terminal and with that
image, and verify that `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` report `version` equal to `<hash>`.

#### Scenario: Deployment leaves the install directory on the commit
- **GIVEN** the production installation
- **WHEN** the pipeline deploys a commit `H`
- **THEN** `compose.yaml` of the install directory equals `deploy/compose.yaml` of `H`, `.env` holds
  `DUQ_IMAGE=ghcr.io/duq-ecosystem/duq:H`, and `duq` of the install directory equals `/usr/local/bin/duq` of that image

### Requirement: An installation by the install command is deployable
An installation made by the install command of `README.md`, with no checkout of the repository and no other file in
the install directory, SHALL be deployable by the pipeline. The deployment SHALL need no git, no access to GitHub and
no step by hand on the server after the installation.

#### Scenario: An installation by the install command is deployed
- **GIVEN** the production server's install directory holds only what the install command of `README.md` made:
  `compose.yaml`, `.env`, `duq` and `duq-node`
- **WHEN** a commit `H` is pushed to `master` and its checks pass
- **THEN** the run's deployment step is green, and `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` report
  `"version":"H"`
- **AND** the install directory holds `compose.yaml`, `.env`, `duq` and `duq-node` and nothing else, and `duq` is the
  program of `H`

### Requirement: The version is one file of the source
The file `internal/version/VERSION` SHALL hold the version of the source: four non-negative decimal integers joined by
dots, `major.minor.patch.fix`, followed by one newline. A file of another form SHALL fail the pipeline before anything
is published.

#### Scenario: Pipeline: a malformed version fails the pipeline
- **WHEN** a pull request writes `0.1.0` into `internal/version/VERSION`
- **THEN** the step `Tests` of its pipeline fails, naming the file

### Requirement: A new version publishes a release
After the job `check` of a push of the commit `H` to `master` is green, the pipeline SHALL read the version of `H`. When
the repository has no tag of that version, it SHALL give the image `ghcr.io/duq-ecosystem/duq:H` the tags `<version>`
and `latest` without rebuilding it, then create the GitHub release of that version on `H`, with its tag, titled with
the version, with the text of `internal/version/notes/<version>.md` of `H` as its notes, marked as the latest release.

#### Scenario: Pipeline: the merge of version 0.0.0.0 publishes the first release with its notes
- **WHEN** the commit `H` whose `internal/version/VERSION` holds `0.0.0.0` is pushed to `master` and its checks pass
- **THEN** the job `release` of its pipeline is green
- **AND** `ghcr.io/duq-ecosystem/duq:0.0.0.0` and `ghcr.io/duq-ecosystem/duq:latest` can be pulled without credentials
  and have the digest of `ghcr.io/duq-ecosystem/duq:H`
- **AND** the repository has the tag `0.0.0.0` on `H` and the GitHub release `0.0.0.0`, marked as the latest release,
  whose notes are the text of `internal/version/notes/0.0.0.0.md` of `H`

### Requirement: A released version is not released again
When the repository has the tag of the version of the commit `H` pushed to `master`, the pipeline SHALL tag no image
and create no release.

#### Scenario: Pipeline: a push with a released version leaves the release
- **GIVEN** the release `0.0.0.0` of the commit `H`
- **WHEN** a commit `K` whose `internal/version/VERSION` still holds `0.0.0.0` is pushed to `master` and its checks pass
- **THEN** the job `release` of its pipeline is green and prints `release 0.0.0.0 exists`
- **AND** the tag `0.0.0.0` is on `H`, and the digest of `ghcr.io/duq-ecosystem/duq:latest` is that of
  `ghcr.io/duq-ecosystem/duq:H`

#### Scenario: Pipeline: a pull request releases nothing
- **WHEN** a pull request writes a version that has no release into `internal/version/VERSION` and its checks pass
- **THEN** its pipeline runs no job `release`, and the repository has no tag of that version

### Requirement: The install command installs the latest release
The install command of `README.md` SHALL install the image `ghcr.io/duq-ecosystem/duq:latest`, the latest release.
`SECURITY.md` SHALL state that only the latest release is supported.

#### Scenario: The install command installs release 0.0.0.0
- **GIVEN** the release `0.0.0.0` of the commit `H` is the latest release
- **WHEN** the install command of `README.md` is run as root on the production server
- **THEN** `GET /health` reports `"version":"H"`

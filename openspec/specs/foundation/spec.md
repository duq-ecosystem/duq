# foundation Specification

## Purpose

The processes of Duq start from one command and one configuration file, report their own state, reach each other over
gRPC by a versioned message contract, and every change to the repository is checked, published, and deployed by
one pipeline.

Scenario titles are unique. A scenario is verified on the production installation against the real services before
its change is archived; a scenario whose title starts with `Pipeline:` is verified by the pipeline run that deploys
it.

## Requirements

### Requirement: Container logs are bounded
Every service in `compose.yaml` SHALL write its log through the `json-file` driver with `max-size` 10m and `max-file`
5, so that the logs of one container never exceed 50 MB on disk.

#### Scenario: Container log limits are applied
- **GIVEN** the running stack of scenario "Stack starts from the example configuration"
- **WHEN** `docker inspect` is run on each of its containers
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

### Requirement: Core announces readiness
The core SHALL create the database pool before it opens the HTTP port. Once it accepts
HTTP connections it SHALL write to standard output one JSON line with `"msg":"listening"` and a field `addr` holding
the actual `host:port` it listens on. When `DUQ_HTTP_ADDR` has port 0, `addr` SHALL hold the port the operating system
assigned.

#### Scenario: Core writes the listening line
- **GIVEN** a valid configuration with `DUQ_HTTP_ADDR=127.0.0.1:0`
- **WHEN** the core is started
- **THEN** standard output contains a JSON line with `msg` equal to `listening` and `addr` equal to `127.0.0.1:<port>`
- **AND** an HTTP request to that `addr` is answered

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

### Requirement: The message contract is checked by tools
The pipeline SHALL fail when a file under `proto/` violates the Buf `STANDARD` lint rules, when deleting
`internal/gen` and generating it again leaves any difference in the working tree, or when a change breaks a message
present in the base commit (Buf `FILE` breaking rules). A message is retired only by deleting its file and naming it
in `proto/buf.yaml` under `FILE_NO_DELETE`.

#### Scenario: Pipeline: generated code is current
- **WHEN** the pipeline deletes `internal/gen` and runs code generation
- **THEN** `git status --porcelain` prints nothing

#### Scenario: Pipeline: contract passes lint and compatibility
- **WHEN** the pipeline runs Buf lint and the Buf breaking check against the base commit
- **THEN** both exit with code 0

### Requirement: Node reads its configuration from the environment
The node SHALL read `DUQ_NODE_NAME`, `DUQ_NODE_CORE_ADDR` and `DUQ_NODE_KEY` from its environment at start. If one
of them is absent, empty, or cannot be parsed, `DUQ_NODE_NAME` does not match `^[a-z0-9]+(-[a-z0-9]+)*$`, or
`DUQ_NODE_KEY` is not 64 hexadecimal digits, the node SHALL write one line `duq-node: <error>` to standard error,
where the error names the variable, and exit with code 1.

#### Scenario: Node name with a forbidden character
- **GIVEN** `DUQ_NODE_NAME=my.node`
- **WHEN** the node is started
- **THEN** it exits with code 1
- **AND** standard error is one line that starts with `duq-node: ` and contains `DUQ_NODE_NAME`

#### Scenario: Node variable absent
- **GIVEN** an environment without `DUQ_NODE_CORE_ADDR`
- **WHEN** the node is started
- **THEN** it exits with code 1
- **AND** standard error contains `DUQ_NODE_CORE_ADDR`

#### Scenario: Pipeline: Node key of a wrong form
- **GIVEN** `DUQ_NODE_KEY=abc`
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error contains `DUQ_NODE_KEY` and does not contain `abc`

### Requirement: Node answers information requests
The node SHALL answer every `duq.node.v1.InfoRequest` the core sends on its stream with a
`duq.node.v1.InfoResponse` holding its name and build revision, after writing one JSON line with
`"msg":"info request"` and the field `request_id`. Each time the core has accepted its stream, the node SHALL
write to standard output one JSON line with `"msg":"ready"` and a field `name`.

#### Scenario: Node answers an information request
- **GIVEN** a node built with revision `R`, started with `DUQ_NODE_NAME=alpha`, that has written the `ready` line
- **WHEN** the core sends on its stream an `InfoRequest` with the request identifier `0123`
- **THEN** the node replies with an `InfoResponse` with `name` equal to `alpha` and `version` equal to `R`
- **AND** the node's standard output contains a JSON line with `msg` equal to `info request` and `request_id` equal
  to `0123`

### Requirement: Node reports readiness to the service manager
When the environment variable `NOTIFY_SOCKET` is set, the node SHALL send the datagram `READY=1` to the Unix socket
it names, once, immediately before it writes its first `ready` line; if sending fails, the node SHALL write
`duq-node: <error>` to standard error and exit with code 1. When the variable is not set, the node SHALL send nothing.

#### Scenario: Node sends the readiness datagram
- **GIVEN** the node installed as the service `duq-node` by `duq-node install` and a reachable core
- **WHEN** `systemctl restart duq-node` is run
- **THEN** the command returns once the node has written its `ready` line, and `systemctl is-active duq-node` prints
  `active`

#### Scenario: Node fails when the readiness socket is missing
- **GIVEN** a node started with `NOTIFY_SOCKET` set to a path where no socket exists and a reachable core
- **WHEN** the core accepts its stream
- **THEN** it exits with code 1 without writing a `ready` line, and standard error starts with `duq-node: `

### Requirement: Processes stop on a termination signal
On `SIGTERM` or `SIGINT` the core SHALL end everything it runs — the HTTP server and its requests in progress, the
link of the nodes and its streams, the agent, the sign-ins to the connectors' servers under way — then close its
engine and its database connections, and exit with code 0. On the same signals the node SHALL close its connection
to the core and exit with code 0.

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
`duq-node install` SHALL exit with 1 and end standard error with the line `duq-node: <cause>`, calling no
`systemctl`, when `--env-file` is absent, relative, no regular file or unreadable (the cause is the system's error),
when a flag is unknown, when an argument follows the flags, or when the unit cannot be written, which leaves no file.
A failed `systemctl` call SHALL end it the same way after that call's standard error; the cause holds the call's
arguments, and no later call is made.

#### Scenario: Install with a relative path
- **WHEN** `duq-node install --env-file .env --unit-dir <dir>` is run
- **THEN** the exit code is 1, no unit file is written, and `systemctl` is not called
- **AND** standard error is `duq-node: --env-file must be an absolute path: .env`

#### Scenario: Install with a missing environment file
- **WHEN** `duq-node install --env-file /nonexistent/.env --unit-dir <dir>` is run
- **THEN** the exit code is 1, no unit file is written, and `systemctl` is not called
- **AND** standard error is `duq-node: stat /nonexistent/.env: no such file or directory`

#### Scenario: Pipeline: Install with an environment file that is a directory
- **GIVEN** a directory at an absolute path
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir>` is called through the program's function
- **THEN** it returns 1, standard error is `duq-node: --env-file is not a regular file: <path>`, and no unit file is
  written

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
On every pull request and every merge group the pipeline SHALL run on a clean GitHub-hosted runner: the linter;
the message contract checks; the vulnerability scan; all tests under the race detector; strict OpenSpec validation; a
secret scan of the git history. It SHALL fail when any of them fails and SHALL NOT call a model provider or
Telegram. A push to `master` SHALL run none of them: its commit is the one its merge group checked.

#### Scenario: Pipeline: passing push is green
- **WHEN** a pull request that satisfies every check is added to the merge queue, and the queue pushes its commit to
  `master`
- **THEN** the run of the merge group is green and its log shows each check executed, and the run of the push shows
  the job `check` skipped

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
Every service in `compose.yaml` that has a health check SHALL be checked every second during the first 60 seconds
after its container starts and every 30 seconds after that, and SHALL count as unhealthy after 3 consecutive failed
checks outside those first 60 seconds.

#### Scenario: Health check timing is applied
- **GIVEN** the stack started by `docker compose up -d --wait`
- **WHEN** the containers of the services `postgres` and `duq`, and of `engine` when it runs, are inspected
- **THEN** each reports a health check with interval 30 s, start period 60 s, start interval 1 s, timeout 5 s, and
  3 retries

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
- **THEN** its Postgres container runs an image of `ghcr.io/duq-ecosystem/mirror`, and no container of the
  installation runs Caddy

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

### Requirement: Only a program the project signed is deployed
Before it replaces anything `duq deploy <hash>` SHALL verify that `duq` and `duq-node` of the image are signed by the
project's release key for `<hash>`, and SHALL otherwise fail with `<program> of "<hash>" is not signed by the project's
release key` and change nothing.

#### Scenario: Pipeline: Only the program that was signed is taken
- **GIVEN** the signature of the program `duq-node` of the commit `abc`
- **WHEN** `release.Verify` is asked for it, for another key, another program, another commit, other content and no
  signature
- **THEN** it returns no error for the first and names the program and the commit for each of the others

#### Scenario: Pipeline: A deployment replaces its program only by one the project signed
- **GIVEN** an installation, and an image in memory whose `duq` or `duq-node` has the signature of another commit, of
  other content, or none
- **WHEN** the step of a deployment that replaces `duq` runs, and again with both signatures valid
- **THEN** it fails and `duq` is the program of before; with both valid `duq` is that of the image

### Requirement: The pipeline signs the programs it publishes
The pipeline SHALL sign `duq` and `duq-node` of every image it publishes, over the program's name, the commit and the
SHA-256 of the content, with an Ed25519 key that only the environment `production` holds, and SHALL put each signature
beside its program as `<program>.sig`. The programs SHALL hold the public half.

#### Scenario: Pipeline: A published image holds the signature of its programs
- **GIVEN** the production installation whose `duq` verifies signatures
- **WHEN** a commit `H` is pushed to `master`
- **THEN** the steps `Sign`, `Publish` and `Deploy` of the job `release` are green, and `GET /health` reports `H`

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

### Requirement: The install command installs the latest release
The install command of `README.md` SHALL install the image `ghcr.io/duq-ecosystem/duq:latest`, the latest release.
`SECURITY.md` SHALL state that only the latest release is supported.

#### Scenario: The install command installs release 0.0.0.0
- **GIVEN** the release `0.0.0.0` of the commit `H` is the latest release
- **WHEN** the install command of `README.md` is run as root on the production server
- **THEN** `GET /health` reports `"version":"H"`

### Requirement: The core reports its health
`GET /health` SHALL return, with content type `application/json`, a JSON object with exactly two fields: `version`
(the build revision) and `postgres` (a boolean), true when a ping to Postgres made for this request succeeds. The
status SHALL be 200 when it is true and 503 otherwise. The result SHALL NOT be cached.

#### Scenario: Health with both dependencies reachable
- **GIVEN** the core built with revision `R`, started with a reachable Postgres
- **WHEN** a client requests `GET /health`
- **THEN** the status is 200 and the body is the JSON object `{"version":"R","postgres":true}`

#### Scenario: Health with Postgres unreachable
- **GIVEN** a running core whose Postgres became unreachable after the core started
- **WHEN** a client requests `GET /health`
- **THEN** the status is 503, and `postgres` is false

### Requirement: A green master is deployed and verified
For a push of commit `H` to `master`, and only while `H` is the head of `master`, the pipeline SHALL deploy it by
running `duq deploy H` on the production server, and SHALL verify there that `GET /health` and
`GET /nodes/<DUQ_NODE_NAME>` return 200 with `version` equal to `H`. The deployment SHALL be the step of the job
`release` that follows the publication of the image of `H`. The run SHALL fail when a step or a verification fails.
Deployments SHALL NOT overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** the merge queue pushes a commit with hash `H` to `master`, and it is still the head of `master`
- **THEN** the steps `Publish` and `Deploy` of the job `release` are green, in that order
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`

### Requirement: The version is the one file of the source
The file `internal/version/VERSION` SHALL hold the version of the source: four non-negative decimal integers joined by
dots, `major.minor.patch.fix`. A version of another form SHALL fail the pipeline before anything is published.

#### Scenario: Pipeline: A version of three parts fails the tests
- **WHEN** a pull request writes `0.1.0` into `internal/version/VERSION`
- **THEN** the step `Tests` of its pipeline fails with an error of `NotesSince` that names `0.1.0`

### Requirement: The stack starts with one command

With Docker and a `.env` that sets every variable of `.env.example`, `docker compose up -d --wait` SHALL start
Postgres, the core and the service `packages`, and the service `engine` when `COMPOSE_PROFILES` names `runtime`, and
SHALL exit with 0 only once each service with a health check is healthy. The core's HTTP and node ports SHALL be
published on `127.0.0.1` only, at `DUQ_HTTP_PORT` and `DUQ_NODES_PORT`; the stack SHALL publish no other port.

#### Scenario: Stack starts from the example configuration
- **GIVEN** the install directory of the production server, whose `.env` the install command made from
  `.env.example`, naming the image of the commit `H`
- **WHEN** `docker compose up -d --wait` is run there, and the node is running
- **THEN** the command exits with code 0
- **AND** `GET /health` returns 200 with `version` equal to `H`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with `version` equal to `H`
- **AND** `docker compose ps --format json` shows the two published ports of the core bound to `127.0.0.1` only,
  and no other published port
- **AND** a text message of the owner in Telegram is answered, also after `docker compose down` followed by
  `docker compose up -d --wait`

#### Scenario: Stack refuses a missing variable
- **GIVEN** an environment file that equals `.env.example` without `DUQ_POSTGRES_PASSWORD`
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code and its output names `DUQ_POSTGRES_PASSWORD`
- **AND** no container of the project exists

### Requirement: A program runs only the commands it has
`duq` SHALL run the core without arguments, and otherwise the command its first argument names: `healthcheck`, `login`, `install`, `pair`, `credential`, `node`, `nest`, `engine`, `packages`, `switch`, `deploy`, or `eval`. `duq-node` SHALL run the node, or `install`, `upgrade`, or `uninstall`. Another first argument SHALL end the program with `<program>: unknown command: <argument>`, and an argument a command does not take with `<program>: unexpected argument: <argument>`, both with exit code 1.

#### Scenario: Unknown core subcommand
- **WHEN** `duq frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq: unknown command: frobnicate`

#### Scenario: Unknown node subcommand
- **WHEN** `duq-node frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq-node: unknown command: frobnicate`

#### Scenario: Extra argument after healthcheck
- **WHEN** `duq healthcheck extra` is run
- **THEN** the exit code is 1 and standard error is `duq: unexpected argument: extra`

### Requirement: The engine runtime is mounted into the service engine
The file named by `DUQ_ENGINE_RUNTIME`, the executable of the engine runtime on the host, SHALL be mounted read-only
into the container of the service `engine`, and the runtime's own files SHALL be kept in the volume `engine-data`
mounted there. Neither SHALL be mounted into the core's container. When that file does not exist and
`COMPOSE_PROFILES` names `runtime`, `docker compose up -d --wait` SHALL fail.

#### Scenario: Stack refuses a missing runtime
- **GIVEN** an environment file that equals `.env.example` except that `COMPOSE_PROFILES` is `runtime` and
  `DUQ_ENGINE_RUNTIME` names a file that does not exist
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code
- **AND** no container of the service `engine` is running

### Requirement: No variable has a default in code
A program SHALL read its configuration from its environment at its start, each command only the variables it uses,
and no variable SHALL have a default in code. A variable that is absent, empty where a value is needed, or of a
wrong form SHALL end the program with one line `<program>: <error>` that names the variable, and the exit code 1.
`deploy/.env.example` SHALL list every variable of an installation.

#### Scenario: Core variable absent
- **GIVEN** an environment without `DUQ_POSTGRES_DSN`
- **WHEN** the core is started
- **THEN** it exits with code 1
- **AND** standard error is one line that starts with `duq: ` and contains `DUQ_POSTGRES_DSN`

#### Scenario: Unparseable database address
- **GIVEN** `DUQ_POSTGRES_DSN` set to `not a dsn`
- **WHEN** the core is started
- **THEN** it exits with code 1
- **AND** standard error contains `DUQ_POSTGRES_DSN`

#### Scenario: Address already in use
- **GIVEN** `DUQ_HTTP_ADDR` set to an address another process listens on
- **WHEN** the core is started
- **THEN** it exits with code 1
- **AND** standard error contains `DUQ_HTTP_ADDR`

### Requirement: The core reads where it listens and what it stores in
The core SHALL read `DUQ_HTTP_ADDR` and `DUQ_NODES_ADDR`, each a `host:port` it listens on,
refused when it cannot be listened on; `DUQ_POSTGRES_DSN`, a connection string of pgx, refused when it does not
parse or the database does not answer; and `DUQ_STORE_KEY`, 64 hexadecimal digits. It SHALL listen on no
third address.

#### Scenario: Pipeline: A node address that is no address stops the core
- **GIVEN** a complete environment with `DUQ_NODES_ADDR=nowhere`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is one line that starts with `duq: DUQ_NODES_ADDR: `

### Requirement: The core reads its channel, its engine and its node
The core SHALL read `DUQ_DEFAULT_CHANNEL` and `DUQ_ENGINE`, each the name of a registered adapter, and
`DUQ_NODE_NAME`, a name of the nodes' pattern. For an engine with a runtime it SHALL read `DUQ_ENGINE_ADDR` alone,
the `host:port` of the service `engine`; for one without, `DUQ_ENGINE_TIMEOUT`, seconds above zero, and
`DUQ_ENGINE_URL`, an absolute `http` or `https` address.

#### Scenario: Pipeline: An engine nobody registered stops the core
- **GIVEN** a complete environment with `DUQ_ENGINE=nobody`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is one line that starts with `duq: DUQ_ENGINE: `

#### Scenario: A node name outside the pattern stops the core
- **GIVEN** a complete environment with `DUQ_NODE_NAME=My.Node`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is one line that starts with `duq: DUQ_NODE_NAME: `

### Requirement: The core reads the bounds it gives the application
The core SHALL read, each an integer above zero, `DUQ_TOOLS_SEARCH_LIMIT`, `DUQ_TOOLS_LISTING_LIMIT`,
`DUQ_JOURNAL_TURNS`, `DUQ_JOURNAL_TEXT_LIMIT`, `DUQ_JOURNAL_RESULT_LIMIT`, `DUQ_CONNECTORS_SEARCH_LIMIT`,
`DUQ_CONNECTORS_TIMEOUT`, `DUQ_CONNECTORS_SIGNIN_TIMEOUT`, `DUQ_CONNECTORS_TEXT_LIMIT`,
`DUQ_CONNECTORS_RESULT_LIMIT`, `DUQ_CONNECTORS_BODY_LIMIT` and `DUQ_ENGINE_DOWN_AFTER` (seconds);
`DUQ_CONTEXT_KEEP_TURNS`, zero or more; and `DUQ_MCP_REGISTRY_URL`, an absolute `http` or `https` address.

#### Scenario: Pipeline: A bound that is not above zero stops the core
- **GIVEN** a complete environment with `DUQ_CONNECTORS_TIMEOUT=0`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is `duq: DUQ_CONNECTORS_TIMEOUT: not above zero: 0`

#### Scenario: Pipeline: A count of kept turns below zero stops the core
- **GIVEN** a complete environment with `DUQ_CONTEXT_KEEP_TURNS=-1`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is `duq: DUQ_CONTEXT_KEEP_TURNS: below zero: -1`

#### Scenario: Pipeline: DUQ_ENGINE_DOWN_AFTER not above zero stops the core
- **GIVEN** a complete environment with `DUQ_ENGINE_DOWN_AFTER=0`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is `duq: DUQ_ENGINE_DOWN_AFTER: not above zero: 0`

#### Scenario: Pipeline: A journal bound that is absent or not above zero stops the core
- **GIVEN** a complete environment with `DUQ_JOURNAL_TURNS`, `DUQ_JOURNAL_TEXT_LIMIT`, or `DUQ_JOURNAL_RESULT_LIMIT`
  absent or set to `0`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error names the missing or invalid variable

### Requirement: The commands read only what they use
`duq healthcheck` SHALL read `DUQ_HTTP_ADDR` alone. `duq engine` SHALL read `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND` and
`DUQ_ENGINE_DIR` (absolute paths), `DUQ_ENGINE_TIMEOUT`, `DUQ_ENGINE_GRPC_ADDR` and `PATH`, and its `healthcheck`
`DUQ_ENGINE_GRPC_ADDR` alone. `duq pair`, `duq credential` and `duq node` SHALL read `DUQ_POSTGRES_DSN` and
`DUQ_STORE_KEY`, the first two also `DUQ_DEFAULT_CHANNEL`. `duq install` and `duq switch` SHALL read `HOME`.

#### Scenario: Pipeline: The service of the runtime refuses an engine without a runtime
- **GIVEN** the variables of `duq engine` with `DUQ_ENGINE` naming an adapter without a runtime
- **WHEN** `duq engine` is called through the program's function
- **THEN** it returns 1 and standard error is `duq: DUQ_ENGINE: the engine <name> has no runtime`

### Requirement: foundation is built of these packages
The capability SHALL be built of `cmd/duq` (the composition root of the core and of its commands), `internal/api`
(the inbound HTTP adapter), `internal/environment` (the reader of a configuration struct), `internal/atomicfile`
(the replacement of a file whole), `internal/migrations` (the schema, as goose migrations) and `internal/version`
(the revision, the version and its notes). `internal/atomicfile` and `internal/version` SHALL import the standard
library only.

#### Scenario: Pipeline: The linter holds the imports of the packages of foundation
- **WHEN** the linter runs on the repository
- **THEN** each of these packages has its strict rule, and the linter reports nothing

### Requirement: The composition root of the core
`cmd/duq` SHALL read the configuration, open what is outside the process, build the adapters and hand them to the
application, and SHALL hold no use case. It may import any package of the module but a `<port>test` one; nothing
SHALL import it. Its `main` SHALL call one function that takes the revision, the arguments, the environment, the
streams and what the core opens outside its process, and returns the exit status.

#### Scenario: Pipeline: A package that imports a program fails the linter
- **WHEN** the linter checks a file under `internal/` that imports `cmd/duq`
- **THEN** it fails

### Requirement: The commands of duq are one table
Every command of `duq` SHALL be one row of one table: its name and a function of the context and the arguments
after the name. The exit status SHALL be 0 without an error, the code of an error that carries one (3 for a
`--status` that answers no; 2 for a `--status` that cannot tell, for `switch` and `deploy` given wrong arguments; 130
for an interrupt, that of a `--status` included), and 1 otherwise; a `--status` that answers no SHALL print nothing.

#### Scenario: Pipeline: A flag a command does not have is refused
- **WHEN** `duq pair --bogus` is called through the program's function
- **THEN** it returns 1 and standard error is `duq: flag provided but not defined: -bogus`

#### Scenario: Pipeline: A status that answers no ends with 3
- **GIVEN** an identity in memory without an owner
- **WHEN** `duq pair --status` is called through the program's function
- **THEN** it returns 3 and has written nothing to standard output or standard error

### Requirement: What is outside the process is opened in one file
`cmd/duq/outside.go` SHALL be the one place that names what the core opens outside its process: the pool of
Postgres, the HTTP transport of the channel and the engine, the transport of the connectors, the path of the program,
the listener, the dialer and the gRPC client of the engine port, and the stack and the machine through which
`duq install`, `duq switch` and `duq deploy` start a program. One function SHALL open the database and the store of
secrets for the core and for every command.

#### Scenario: Pipeline: A database that cannot be opened stops the core with its error
- **GIVEN** a complete environment and an outside whose database fails to open
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that starts with `duq: `, and nothing listens

#### Scenario: Pipeline: The installer runs through the stack its outside gives
- **GIVEN** an outside whose program lies in a directory of the test and whose stack has no Compose project and
  starts nothing
- **WHEN** `duq install` is called through the program's function
- **THEN** the installation reaches the replacement of `compose.yaml` in that directory, and no program was started

### Requirement: The inbound HTTP adapter owns the routes
`internal/api` SHALL import the standard library, `internal/programs`, `internal/nest`, and `internal/nodes`, and be imported only by `cmd/duq`, which SHALL name no route. The handler `Core` SHALL serve `GET /health`, `GET /nest`, and `GET /nodes/{name}`, and `internal/api` SHALL serve nothing else.

#### Scenario: Pipeline: The handler of the core serves its two routes and no other
- **WHEN** the handler `Core` returns, built on nest and nodes in memory, is asked `GET /health`, `GET /nest`, `GET /nodes/ghost`, and `GET /other`
- **THEN** it answers 200 on `/health` and `/nest` (when connected), 404 with `{"error":"node not found"}` on `/nodes/ghost`, and 404 on `/other`, each with an `X-Request-Id`

### Requirement: The reader of a configuration struct
`internal/environment` SHALL offer `Lookup`, the lookup of `KEY=value` lines; `Parse`, which reads a configuration
struct by its `env` tags through `github.com/caarlos0/env/v11` and names every failed
variable; `Name`, the variable of a field by its tag, which every other error about a variable names; and
`Positive`, which refuses a value not above zero as `<variable>: not above zero: <value>`. It SHALL import
the standard library and that module.

#### Scenario: Pipeline: Every failed variable is named in one error
- **WHEN** a struct of two integer variables is read from a lookup that gives both a value that is no integer
- **THEN** the one error names both variables

### Requirement: The replacement of a file whole
`atomicfile.Write` SHALL write a temporary file beside the path,
give it the mode whatever the umask, sync it and rename it over the path; a failure SHALL leave the path untouched
and remove the temporary file. Every file Duq replaces SHALL be written by it. It is written by hand rather than
taken as a new direct dependency.

#### Scenario: Pipeline: A write that fails leaves the older file and no other
- **GIVEN** a directory that holds a file, and a write to it that cannot rename over its path
- **WHEN** `Write` returns its error
- **THEN** the older file is as it was, and the directory holds no temporary file

### Requirement: The revision, the version and its notes
`internal/version` SHALL hold `Revision`, set by the linker; `Version()`, the text of the embedded `VERSION`;
`Since`: the notes `<version>.md` of a directory after the last version up to the current one, oldest first, or the note of the current one alone when the last is empty or nothing is newer; and
`NotesSince`, `Since` of the embedded notes and `Version()`. A version not of four parts, or a current version
without a note, SHALL be an error.

#### Scenario: Pipeline: The notes since a version are the newer ones, oldest first
- **GIVEN** notes of the versions `0.0.0.1`, `0.0.0.2` and `0.0.0.10`, and the current version `0.0.0.10`
- **WHEN** the notes since `0.0.0.1` are asked
- **THEN** they are those of `0.0.0.2` and `0.0.0.10`, in that order

### Requirement: What foundation stores
`migrations.Up` SHALL apply, in order, every embedded file
`internal/migrations/*.sql` the database lacks, and wrap a failure as `migrate the database: <cause>`. The
capability SHALL store only the table `goose_db_version`, which goose makes and owns. A migration that reached
`master` SHALL NOT be edited. The capability keeps no secret; `.env` holds `DUQ_POSTGRES_PASSWORD`, `DUQ_STORE_KEY`
and `DUQ_NODE_KEY`.

#### Scenario: Pipeline: A migrated database names the migrations it has
- **WHEN** the migrations are applied to an empty database
- **THEN** the table `goose_db_version` holds a row for each file of `internal/migrations`, and applying them again
  adds none

### Requirement: The libraries of foundation
The capability SHALL use `github.com/caarlos0/env/v11` to read variables, `github.com/pressly/goose/v3` to migrate,
`github.com/jackc/pgx/v5` (`pgxpool`, and `stdlib` for goose) for the database, `google.golang.org/grpc` for the
link of the nodes, the engine port and its health service, `code.dny.dev/ssrf` for the dialer of the connectors, and
the standard `flag`, `log/slog` and `net/http`. Written by hand: `atomicfile.Write`, and the order of four-part
versions, which no library has.

#### Scenario: Pipeline: The core's log is lines of JSON
- **WHEN** the core's function runs to its `listening` line
- **THEN** every line of its standard output is one JSON object with `time`, `level` and `msg`

### Requirement: A pull request reaches master through a merge queue

A pull request SHALL reach `master` only through the merge queue, merged by rebase once the required checks pass on
its merge group. The job `analysis` SHALL run the analysis of SonarQube Cloud of every pull request of a branch of
this repository and of every push to `master`, ended by the next push, and fail when the quality gate fails. The
analysis of a push SHALL read the coverage of the run of its merge group. A pull request of a fork SHALL NOT be analysed.

#### Scenario: Pipeline: A pull request is analysed by the pipeline

- **WHEN** a pull request of a branch of this repository is opened or pushed to
- **THEN** its job `analysis` runs the analysis and ends as the quality gate does, and the pull request shows the
  analysis of SonarQube Cloud

#### Scenario: Pipeline: A pull request reaches master through the queue

- **WHEN** a pull request whose checks passed is added to the merge queue while `master` has moved since its branch
  was cut
- **THEN** it is merged into `master` by rebase without its branch being updated by hand, after the required checks
  passed on its merge group

#### Scenario: Pipeline: Master is analysed with the coverage of its merge group

- **WHEN** the merge queue pushes a commit to `master`
- **THEN** the job `analysis` of that push downloads the artifact `coverage` of the run of the event `merge_group`
  of that commit, and ends as the quality gate does

#### Scenario: Pipeline: A pull request of a fork is not analysed

- **WHEN** a pull request whose branch is of another repository is opened
- **THEN** its job `analysis` is skipped and its job `check` runs

#### Scenario: Pipeline: The analysis of an older push is ended by the next

- **WHEN** a commit is pushed to `master` while the analysis of an earlier push runs
- **THEN** that analysis is cancelled, and the one of the new push ends as the quality gate does

### Requirement: Only a program's outside.go opens a connection
Outside tests, no Go file but `cmd/duq/outside.go`, `cmd/duq-node/outside.go` and the host adapter's notification
of readiness to systemd's socket SHALL name what opens a connection or a listener: a dialer, a listener, a resolver,
`http.Transport`, a `net/http` call that makes its own client or server, an `httptest` server, a gRPC client, a pgx
pool or connection, an SMTP or RPC dial, a socket. Every other file SHALL take them as values.

#### Scenario: Pipeline: A connection opened outside outside.go fails the linter
- **WHEN** the linter checks a file under `internal/` or `cmd/`, other than an `outside.go` and a test, that builds a
  `net.Dialer`, a `net.ListenConfig` or an `http.Transport`, or calls `grpc.NewClient`, `http.Get` or `net.Listen`
- **THEN** it fails, naming the identifier and `a program opens a connection or a listener in its outside.go alone`

#### Scenario: Pipeline: A client that wraps a given transport passes the linter
- **WHEN** the linter checks a file under `internal/` that builds an `http.Client` whose `Transport` is a value it
  was given
- **THEN** it reports nothing for that literal

### Requirement: A client of a given transport refuses none
A constructor of this repository that wraps the `http.RoundTripper` it is given in an `http.Client` SHALL return an
error for a nil one: the client of the MCP servers, the client of the MCP Registry, and the bot of the Telegram
adapter.

#### Scenario: Pipeline: A client built without a transport is refused
- **WHEN** the client of the MCP servers, the client of the MCP Registry or the Telegram channel is built with a nil
  transport
- **THEN** its constructor returns an error

### Requirement: The table of commands is the one place of an interrupt
The table of the commands of `duq` SHALL mark the commands that wait for the owner: `login`, `install`, `pair`,
`credential`, `node`, `deploy` and `switch`. A marked command that fails after `SIGINT` or `SIGTERM` arrived, or
with the error of a program that `SIGINT` ended or that exited with the status 130, SHALL end as an interrupt,
whatever step failed, and the table SHALL be the one place that makes it so. `healthcheck` and `engine` SHALL end with their own error.

#### Scenario: Pipeline: A command that waits for the owner and fails after a signal ends as an interrupt
- **GIVEN** a context that has ended, as after `SIGINT` or `SIGTERM`, and no variable of Duq
- **WHEN** each of `login`, `install`, `pair`, `credential`, `node`, `deploy`, `switch`, `healthcheck` and `engine`,
  and `switch` to an engine that is none from an install directory,
  is run in it
- **THEN** the first seven and that `switch` end with the interrupt's error, and `healthcheck` and `engine` end with their own error

#### Scenario: Pipeline: A command whose program the owner stopped ends as an interrupt
- **GIVEN** no signal, and a command of the table that waits for the owner
- **WHEN** it fails with an error that wraps the end of a program: by the exit status 130, by `SIGINT`, by the exit
  status 1, and by `SIGKILL`
- **THEN** the first two end with the interrupt's error, and the last two with their own error

### Requirement: The database is healthy once the core can connect to it
The service `postgres` SHALL be healthy only when its server accepts connections over TCP, as the core connects to
it; the server the image initialises an empty data directory with, which listens on no TCP address, SHALL NOT make it
healthy.

#### Scenario: Pipeline: The installer on a fresh machine never meets a database that refuses
- **GIVEN** an install directory whose Compose project has no volume yet
- **WHEN** the installer runs its step `Database`
- **THEN** the step ends with `✓ Database`, and no command it runs in the core's container fails with
  `database unreachable`

### Requirement: An error that ends a program is told on one line

`duq` and `duq-node` SHALL tell an error that ends them as one line of the standard error, `<program>: <error>`, with
each run of the error's white space, its line breaks included, told as one space. One function of
`internal/programs` SHALL write that line for both programs.

#### Scenario: Pipeline: An error of several lines is told on one line

- **WHEN** the error `connection refused`, a line break, a tab and `dial tcp: no route` ends the program `duq-node`
- **THEN** the standard error is the one line `duq-node: connection refused dial tcp: no route`

#### Scenario: Pipeline: Every wrong variable of the core is told on one line

- **WHEN** the core starts with three wrong variables, each named on a line of its own in one error
- **THEN** it exits with 1, and the standard error is one line that starts with `duq: ` and names the three

### Requirement: The core checks before it opens

The core SHALL refuse what it can refuse without its store — a variable, the engine's configuration, the default
channel's name, the clients of the MCP servers and of the Registry, the discovery — before it opens its database.
With the database open it SHALL build the default channel and ask the platform to accept its credential before it
opens anything else. A core that refuses its start SHALL exit with 1 and one line, its database closed and no
listener opened.

#### Scenario: Pipeline: A core without a transport of the connectors opens no database
- **GIVEN** a complete environment, an outside without a transport of the connectors, and a database that fails the
  test when it is opened
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that starts with `duq: ` and holds `has no transport`, and the
  database was not opened

#### Scenario: Pipeline: A credential the platform refuses stops the core before it listens
- **GIVEN** a complete environment, a database in memory with a kept credential, a channel whose check refuses the
  credential with `refused`, and a listener that fails the test when it is opened
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that holds `refused`, and the database was closed once

#### Scenario: Pipeline: A core whose agent cannot be built leaves nothing open
- **GIVEN** a complete environment, a database in memory with a kept credential, a default channel that does not
  show approval cards, and a listener that fails the test when it is opened
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that names the channel, the database was closed once, and no
  goroutine the core started is left

### Requirement: What the core runs has one owner

One function of `cmd/duq` SHALL open what the core runs — the engine, one context, and in it the sign-ins, the HTTP
server, the link of the nodes, the listeners and the agent — and SHALL close it in one place that every return
after the opening passes. Nothing else SHALL close a part of the core but the function that opens and closes the
database. A failure of the second listener SHALL close the first and name `DUQ_NODES_ADDR`.

#### Scenario: Pipeline: A node listener that cannot be opened closes the HTTP listener
- **GIVEN** a core whose outside opens the listener of `DUQ_HTTP_ADDR` and refuses the one of `DUQ_NODES_ADDR` with
  `in use`
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is `duq: DUQ_NODES_ADDR: in use`, and the listener of `DUQ_HTTP_ADDR` was
  closed

#### Scenario: Pipeline: A stop answers the request under way and ends the core
- **GIVEN** a core that serves on listeners in memory, and a request of `GET /health` under way whose database
  answers only when the request's context has ended
- **WHEN** the context of the core's function is ended
- **THEN** the request is answered with the status 503, the core's function returns without an error, both
  listeners are closed, the database was closed once, and no goroutine the core started is left

#### Scenario: A core stopped and started again serves the owner as before
- **GIVEN** the production installation deployed with this change
- **WHEN** the core is stopped with `docker compose stop core` and started again with `docker compose up -d --wait`
- **THEN** `docker compose ps --all` showed the stopped core as `Exited (0)`, `GET /health` of the started core
  answers 200, and the owner's next message is answered

### Requirement: The first thing that ends the run ends the core

Whatever ends the run SHALL end its one context with itself as the cause: the signal, a refusal of the start, the
end of a server or of the agent, a notice the agent did not take. The first cause SHALL be the outcome: the status
1 and one line that holds it, and the status 0 for the signal. A part that failed SHALL end every other part, a
request under way included; an error of the closing SHALL be joined.

#### Scenario: Pipeline: A part that fails ends a request under way
- **GIVEN** a core that serves on listeners in memory, a request of `GET /health` under way whose database answers
  only when the request's context has ended, and a listener of the nodes that then fails with `broken`
- **WHEN** the listener of the nodes fails
- **THEN** the core's function returns 1, standard error is one line that holds `broken`, and the request was
  answered

#### Scenario: Pipeline: A stop while the agent starts is no error
- **GIVEN** a core whose journal ends the context of the core's function when it is first read, and returns that
  context's error
- **WHEN** the core's function is called
- **THEN** it returns without an error

### Requirement: The node's unit names its paths as systemd reads them
The unit `duq-node.service` SHALL name its two paths so that systemd reads each as the path it is: a percent sign is
written doubled, the value of `EnvironmentFile=` is the path whole and unquoted, and the executable is the one quoted
item of `ExecStart=`. A unit systemd read without a defect SHALL be kept in
`internal/node/host/testdata/odd-paths.service`, its first line naming that systemd.

#### Scenario: Pipeline: The node's unit names a path with a space and a percent sign as systemd reads it
- **GIVEN** the environment file `/opt/my duq %h/.env` and the executable `/opt/my duq %h/duq-node`
- **WHEN** the unit's text is written
- **THEN** it is the recorded unit: `EnvironmentFile=/opt/my duq %%h/.env` and
  `ExecStart="/opt/my duq %%h/duq-node"`, every other line as for any path

#### Scenario: The node installed again starts under its unit
- **GIVEN** the production installation
- **WHEN** the install command is run on the server again
- **THEN** `systemctl is-active duq-node` answers `active`, and `systemctl show -p ExecStart -p EnvironmentFiles
  duq-node` names the node's executable and the installation's `.env` as the paths they are

### Requirement: The pipeline checks a merge group
The pipeline SHALL run for the event `merge_group` every check of the job `check`, on the commit of the group, the
message contract checked against the group's base, `merge_group.base_sha`. After every check passes, the run of a
merge group SHALL keep the image of its commit, the one its tests ran on, as the artifact `image` of the run; it
SHALL publish nothing and deploy nothing. The workflow `environment` SHALL NOT run for a branch
`gh-readonly-queue/**`.

#### Scenario: Pipeline: A merge group is checked, and neither published nor deployed
- **GIVEN** a merge queue on `master` that requires the check `check`
- **WHEN** a pull request is added to the queue
- **THEN** a run of the event `merge_group` runs the job `check` on the commit `H` of the branch
  `gh-readonly-queue/master/…`, the run holds the artifact `image`, the job `release` is skipped, and the check is
  reported on that commit
- **AND** no run of the workflow `environment` exists for that branch, and the push of `H` to `master` that the
  queue then makes starts the run that publishes and deploys `H`

### Requirement: A test starts the services beside the core on the real Docker Compose

A test of `test/compose` SHALL start Postgres and the services `engine` and `packages` of `deploy/compose.yaml` on the
real Docker Compose, with the image of the commit, wait by `docker compose up --wait` until all are healthy, and
remove the project with its volumes. It SHALL start no other service, SHALL run no `duq deploy` and SHALL read the
text of no file of the stack.

#### Scenario: Pipeline: The services beside the core become healthy on the real Docker Compose
- **GIVEN** a directory with `compose.yaml` and a `.env` made of `.env.example` with the image of the commit, an
  engine adapter with a runtime and an executable file as `DUQ_ENGINE_RUNTIME`
- **WHEN** `docker compose up -d --wait postgres engine packages` is run there
- **THEN** it exits with 0, `docker compose ps --format json` shows the three services healthy, and
  `docker compose down --volumes` leaves no container and no volume of the project

### Requirement: The integration tests start no reaper
The tests of `test/integration` SHALL start their Postgres without the reaper container of the test library: the run
itself stops the container it started when it ends. A run of the tests SHALL pull no image that the repository does
not name by digest, on a developer's machine as in the pipeline.

#### Scenario: Pipeline: The tests pull no image the repository does not pin
- **WHEN** the pipeline runs the step `Tests` on a runner
- **THEN** the log of the step names no image `testcontainers/ryuk`, under any registry, and every image it names
  as pulled is one the repository names with `@sha256:`

### Requirement: The programs and the installer share their names
`internal/programs` SHALL be the one place of what `duq`, `duq-node` and the installer that starts them agree on:
the names of the commands the installer runs (`credential`, `pair`, `login`, `node`, `install`, `switch`), the flags
`--status`, `--name` and `--env-file`, the exit statuses `StatusNo` (3) and `StatusInterrupted` (130), and the paths
`/health` and `/nodes/<name>`. It SHALL import nothing of this module, and no other package SHALL write one of them
as a literal.

#### Scenario: Pipeline: The installer asks a status the program answers
- **GIVEN** the image of the commit and an install directory without a kept credential, on the real Docker Compose
- **WHEN** `duq install` runs there without a terminal and with an empty standard input
- **THEN** it fails with `no answer to the question` of the channel's credential, and not with an error of a status
  command

### Requirement: A deployment is safe to repeat
A deployment SHALL be safe to repeat: one that is stopped leaves each file of the installation whole, the old one or
the new one, and the next deployment, of that commit or of a later one, SHALL bring the installation to its commit.

#### Scenario: Pipeline: A deployment run again leaves production on its commit
- **GIVEN** a run of `master` whose job `release` deployed the commit `H`
- **WHEN** that job is run again
- **THEN** its step `Deploy` ends green, and `GET /health` and `GET /nodes/<name>` of production answer with `H`

### Requirement: A deployment asks the installation before it replaces anything
After it pulled the commit's image and before it replaces anything `duq deploy` SHALL read if Duq keeps the channel's
credential, an owner and, for an engine whose adapter keeps one, the sign-in; it SHALL ask no system outside Duq. When
one is not kept it SHALL fail with `the installation needs its owner (credential kept: <true|false>, owner paired:
<true|false>, sign-in kept: <true|false>): run the install command on a terminal`, without the last part for other
engines, and change nothing.

#### Scenario: A deployment over a signed-out engine replaces nothing
- **GIVEN** the production installation on the commit `H`, switched in the chat to the engine `claude`, whose token
  is not kept
- **WHEN** the job `release` of a later commit of `master` runs
- **THEN** its step `Deploy` fails, and the last line of its standard error is `duq: the installation needs its owner
  (credential kept: true, owner paired: true, sign-in kept: false): run the install command on a terminal`
- **AND** `duq`, `compose.yaml` and `.env` of the install directory are the files of before, and `GET /health`
  reports `H`
- **AND** after the owner switched back to the signed-in engine, the job run again deploys its commit

#### Scenario: Pipeline: An installation that needs its owner is refused with nothing replaced
- **GIVEN** an installation on an engine with a runtime that keeps its sign-in, and a stack in memory whose status of
  `login` is no
- **WHEN** the question of a deployment is asked
- **THEN** it returns `the installation needs its owner (credential kept: true, owner paired: true, sign-in kept:
  false): run the install command on a terminal`, the stack was asked `--status` of `credential` and of `pair` in the
  service `duq` and of `login` in the service `engine` and nothing else, and `.env` is unchanged

#### Scenario: Pipeline: An installation that needs nobody may be installed without a terminal
- **GIVEN** an installation on an engine without a runtime, and a stack in memory whose statuses are yes
- **WHEN** the question of a deployment is asked
- **THEN** it returns no error, and the status of `login` was asked in the service `duq`

#### Scenario: Pipeline: A question that cannot be asked ends with its error
- **GIVEN** a stack in memory whose status of `credential` is an error, and then an engine that is no adapter
- **WHEN** the question of a deployment is asked
- **THEN** it returns that error, and for the engine an error that names it

#### Scenario: Pipeline: A run without a terminal does not ask an engine that keeps no sign-in
- **GIVEN** an installation on an engine whose adapter keeps nothing of its sign-in, and a stack in memory whose
  status of `login` is no
- **WHEN** the question of a deployment is asked, and again with a status of `pair` that is no
- **THEN** the first returns no error, the stack asked `--status` of `credential` and of `pair` and nothing else, and
  the second returns `the installation needs its owner (credential kept: true, owner paired: false): run the install
  command on a terminal`

#### Scenario: Pipeline: A deployment that asked the installation first deploys its commit
- **GIVEN** the production installation deployed by a `duq deploy` that reads `--status` alone
- **WHEN** the merge queue pushes a commit `H` to `master`
- **THEN** the step `Deploy` of the job `release` is green, and `GET /health` reports `H`

### Requirement: A deployment takes an image that is a repository and a tag

`duq deploy <hash>` SHALL take the image of the commit to be the repository that `DUQ_IMAGE` names under the tag
`<hash>`, written as the owner wrote it. Before it pulls anything it SHALL refuse a `DUQ_IMAGE` without a tag or with
a digest with `DUQ_IMAGE: does not end in :<tag>: "<value>"`, one that is no image reference with
`DUQ_IMAGE: "<value>": <reason>`, and a `<hash>` that is no tag with `the commit "<hash>": <reason>`.

#### Scenario: Pipeline: The image of a commit is the repository of DUQ_IMAGE under the tag of the commit
- **WHEN** `install.CommitImage` is asked for the commit `abc123` of `registry.example/owner/duq:latest`, of
  `localhost:5000/duq:v1` and of `duq:1`
- **THEN** it returns `registry.example/owner/duq:abc123`, `localhost:5000/duq:abc123` and `duq:abc123`

#### Scenario: Pipeline: An image that is not a repository and a tag is refused
- **WHEN** `install.CommitImage` is asked for a commit of `registry.example/owner/duq`, of `localhost:5000/duq`, of
  `registry.example/owner/duq@sha256:<digest>` and of `registry.example/owner/duq:1@sha256:<digest>`
- **THEN** each is refused with `DUQ_IMAGE: does not end in :<tag>: "<value>"`

#### Scenario: Pipeline: An image or a commit that is no reference is refused by name
- **WHEN** `install.CommitImage` is asked for a commit of `registry.example/Duq:1`, and for the commit `no tag` of
  `duq:1`
- **THEN** the first is refused with an error that starts with `DUQ_IMAGE: "registry.example/Duq:1": ` and the
  second with one that starts with `the commit "no tag": `

### Requirement: The pipeline names the product image by a repository it holds

The pipeline SHALL name every image of the product by the variable `PRODUCT` of the workflow `ci`,
`ghcr.io/duq-ecosystem/duq`, and a tag it holds: the commit, the version, `latest`. No step of the pipeline SHALL
read the form of an image.

#### Scenario: Pipeline: The image of a commit is built, published and released under one repository
- **WHEN** the merge queue pushes a commit `H` whose version has no tag yet to `master`
- **THEN** the job `check` of its merge group built `ghcr.io/duq-ecosystem/duq:H`, the steps `Publish` and `Deploy`
  of the push are green, and the job `release` gave that image the tags of the version and `latest`

### Requirement: The transport of the connectors is the standard library's
The transport of the connectors SHALL be a clone of the standard library's `http.DefaultTransport`, with its bounds
of an idle connection and of a TLS handshake, whose dialer refuses an address that is not public through
`code.dny.dev/ssrf`, and which uses no proxy.

#### Scenario: Pipeline: The transport of the connectors closes an idle connection and bounds a handshake
- **WHEN** the transport of the connectors of the real outside is read
- **THEN** its bound of an idle connection and its bound of a TLS handshake are above zero, and it has no proxy

### Requirement: What the node takes of the machine is given by main
`main` of `cmd/duq-node` SHALL give the function it calls the dial of the core and the path of the running program,
as the struct `outside` of `cmd/duq-node/outside.go`; no other file of `cmd/duq-node` SHALL dial the core or ask the
machine for that path. The path SHALL be read once, when the program starts: a program without a path SHALL end
with that error, whatever its command.

#### Scenario: Pipeline: A core the node cannot dial is told by the variable of its address
- **GIVEN** a complete environment and an outside whose dial fails with `no way to <address>`
- **WHEN** the node's function is called
- **THEN** it returns 1 and standard error is `duq-node: DUQ_NODE_CORE_ADDR: no way to <DUQ_NODE_CORE_ADDR>`

#### Scenario: Pipeline: A node whose program has no path does not start
- **GIVEN** a complete environment and an outside whose path of the program fails with `no program`, or is a path
  of nothing
- **WHEN** the node's function is called, with no command and with `install`
- **THEN** it returns 1, standard error is one line of `duq-node: ` with that failure, and the core was not dialled

### Requirement: The image of a commit is published by the push of the commit
The job `release` of a push of the commit `H` to `master` SHALL push to `ghcr.io/duq-ecosystem/duq`, under one tag,
the full commit hash, the image the run of the merge group of `H` built before its tests and kept as its artifact
`image`. It SHALL fail with `no run of a merge group checked this commit` when there is no such run. Nothing SHALL
be pushed from a pull request or from a merge group. Only a release SHALL move the tag `latest`.

#### Scenario: Pipeline: the push of a commit publishes the image its merge group built
- **WHEN** the merge queue pushes the commit `H` to `master`
- **THEN** the step `Publish` of the job `release` downloads the artifact `image` of the run of the event
  `merge_group` of `H` and pushes it, and `ghcr.io/duq-ecosystem/duq:H` can be pulled without credentials
- **AND** that image is of `linux/amd64` and holds `/usr/local/bin/duq` and `/usr/local/bin/duq-node`, whose
  revision is `H`

### Requirement: A job that runs the code of a branch writes no package
The job `check` SHALL hold a token that reads the repository and the packages and writes nothing, for a pull request
and for a merge group. Only these SHALL write a package: the job `release` of a push to `master`, the product image;
the workflow `environment` of a push to `master`, the CI environment image of `master` and its cache; that of a push
to a branch, the image and the cache of the branches and the copies of upstream images.

#### Scenario: Pipeline: The checks of a pull request and of a merge group hold a token that reads
- **WHEN** the job `check` runs for a pull request, and for its merge group
- **THEN** the log of its step `Set up job` shows the permissions of its token as `Contents: read`, `Metadata: read`
  and `Packages: read`

### Requirement: Nothing is checked twice
Each check SHALL run once for the same files upon the same commit of `master`: a merge group whose files a successful
run of this repository has checked upon the same commit SHALL not be checked again, and any other SHALL be checked in
full. A push to `master` SHALL check nothing. The job `analysis` SHALL fail at once when any other job of the run fails,
and SHALL record the checked files and pass only after every other job of the run has passed within three minutes.

#### Scenario: Pipeline: a merge group of checked files is not checked again
- **WHEN** a pull request whose checks passed is merged and `master` has not moved since
- **THEN** its merge group runs the job `checked` alone

#### Scenario: Pipeline: a merge group of new files is checked
- **WHEN** a pull request whose checks passed is merged after `master` has moved
- **THEN** its merge group runs every check

### Requirement: A commit states by its type whether the owner observes it
The subject of every commit SHALL be `<type>(<change>): <sentence>`. The type SHALL be `feat` for a commit that
completes something new the person who talks to Duq can do, whatever the number of rows of `docs/capabilities.md`
it took; `improve` for one that makes something the person could already do behave in a new way; `fix` for one that
makes Duq do what its requirements in force said; and `refactor`, `test`, `docs`, `spec`, `ci`, `build` or `chore`
for one the person does not observe.

#### Scenario: Pipeline: A commit outside the template is refused with the template
- **WHEN** a pull request holds a commit whose subject is `some-change: a sentence`
- **THEN** the step `Commits` of its job `check` fails, and its output ends with the template
  `<type>(<change>): <sentence>`, the types, and the section "Commit messages" of `AGENTS.md`

#### Scenario: Pipeline: A commit of a merge group is checked as a commit of a pull request is
- **WHEN** a pull request whose every commit follows the template is added to the merge queue
- **THEN** the step `Commits` of the merge group's job `check` is green and names the commits of the group

### Requirement: A released commit carries the note for the user in its body
The body of a commit of the type `feat`, `improve` or `fix`, without its trailers, SHALL be the note of its release:
lines in English, in Duq's voice, each one thing the person who talks to Duq can do now or notices. The pipeline
SHALL refuse a pull request with such a commit whose body holds trailers alone or nothing.

#### Scenario: Pipeline: A fix without a note is refused
- **WHEN** a pull request holds a commit `fix(some-change): a sentence` whose body is the trailer `Co-Authored-By`
  alone
- **THEN** the step `Commits` of its job `check` fails and says that a commit of the type `feat`, `improve` or `fix`
  tells in its body what the person notices

### Requirement: The template of a commit message is told in one place
`AGENTS.md` SHALL hold the section "Commit messages": the template, the types with the part each raises, and one
worked example for each of `feat`, `improve`, `fix` and a type that releases nothing. `CONTRIBUTING.md` and the
template of a pull request SHALL refer to that section and SHALL NOT restate it.

#### Scenario: Pipeline: The refusal of a commit names where the template is
- **WHEN** the step `Commits` refuses a commit
- **THEN** its output names the section "Commit messages" of `AGENTS.md`

### Requirement: Compose stack includes the voice service and configuration variables

`deploy/compose.yaml` SHALL define service `voice` (`P-7`, running `${DUQ_IMAGE:?}` with entrypoint `/opt/duq-voice/.venv/bin/python -m duq_voice`, `cap_drop: [ALL]`, `no-new-privileges:true`, network `voice` alone) and connect `duq` (`P-1`) to `voice` (`DUQ_VOICE_ADDR: voice:9094`) while publishing `${DUQ_NODES_PORT:?}:9090` (TLS+SPKI) and keeping `DUQ_HTTP_PORT` on loopback. `deploy/.env.example` SHALL declare `DUQ_VOICE_MAX_BYTES`.

#### Scenario: Pipeline: Stack configuration exposes no Postgres or public ports on voice service
- **GIVEN** `deploy/compose.yaml`
- **WHEN** the `voice` service definition is parsed
- **THEN** it has zero `ports:`, connects only to network `voice`, and receives no `DUQ_POSTGRES_*` or `DUQ_STORE_KEY` variables

### Requirement: A pull request brings one change
A pull request SHALL be short: one change the person who talks to Duq observes, merged as soon as it is done. Its
merge SHALL be one pre-release edge deployment without cutting a version or a GitHub release.

#### Scenario: Two changes before release become one version
- **WHEN** a pull request with a commit `improve` is merged and deployed as edge, and then one with a commit `fix`, and
  then a manual release is triggered via `workflow_dispatch`
- **THEN** the edge deployments create no GitHub release, and the manual release cuts one version holding the notes of both
  changes so the owner is greeted once

### Requirement: A deployed commit carries its version
On `push` to `master`, the job `release` SHALL deploy an edge image (`:<sha>` and `:edge`) carrying the last released
`VERSION` and `<last>+<short-sha>` build metadata without creating a GitHub release. On `workflow_dispatch` on
`master`, it SHALL raise the highest commit type (`feat`→`minor`, `improve`→`patch`, `fix`→`fix`) from the last tag,
collect commit bodies without trailers, and skip releasing if no such commits exist.

#### Scenario: Pipeline: A capability raises the second part and resets the lower ones
- **GIVEN** the last tag `0.3.0.2`
- **WHEN** a pull request with one commit of the type `feat` is merged and `workflow_dispatch` runs on `master`
- **THEN** production runs the version `0.4.0.0`, and the repository has its tag and its GitHub release

#### Scenario: Pipeline: Everything that came since the last version is one version
- **GIVEN** the last tag `0.4.0.1`, and after it commits of the types `fix`, `feat` and `improve`
- **WHEN** `workflow_dispatch` runs on `master`
- **THEN** its version is `0.5.0.0`, whose notes are the bodies of the three commits in that order

#### Scenario: Pipeline: A commit the owner does not observe releases nothing
- **WHEN** a pull request whose commits are of the types `refactor` and `test` is merged
- **THEN** `push` deploys it as edge under `<last>+<short-sha>`, and `workflow_dispatch` prints `nothing to release since <last>` without creating a release

### Requirement: The major part rises on the owner's word
`major` SHALL rise only on the project owner's word, by a pull request that writes `internal/version/VERSION` and its
notes itself. A manual `workflow_dispatch` SHALL take the version of that file when it is higher than the last tag.

#### Scenario: Pipeline: A version written by hand is taken when it is higher
- **GIVEN** the last tag `0.5.0.2`
- **WHEN** a pull request that writes `1.0.0.0` into `VERSION`, and its notes, is merged and `workflow_dispatch` runs on `master`
- **THEN** the released version is `1.0.0.0`, and that of a later `fix` release is `1.0.0.1`

### Requirement: A version is released before it is deployed
On `workflow_dispatch` on `master`, the job `release` SHALL release a new version once its image is published and before
it is deployed: the image gets the tags `<version>` and `latest`, and the GitHub release of the version is created on
the commit, with its tag and its notes, as the latest one. When `master` has moved on by then, it SHALL release
nothing: a later `workflow_dispatch` takes the commits. A deployment that failed is thus never followed by another
content under the same version.

#### Scenario: Pipeline: A deployed commit is released before it is deployed
- **WHEN** `workflow_dispatch` runs on commit `H` on `master` with a `fix` commit after the last tag `0.5.0.2`
- **THEN** the step `Release` of its job `release` creates the tag and the GitHub release `0.5.0.3` on `H` and gives
  `ghcr.io/duq-ecosystem/duq:H` the tags `0.5.0.3` and `latest`, and the step `Deploy` after it deploys `H`

#### Scenario: Pipeline: A push overtaken by a newer one is not released
- **GIVEN** a `workflow_dispatch` run on `master` whose job `release` reaches its step `Release` after a newer push
- **WHEN** the step runs
- **THEN** it creates no release, and a subsequent `workflow_dispatch` on the newer commit holds the commits of both

#### Scenario: Pipeline: a pull request releases nothing
- **WHEN** the checks of a pull request pass
- **THEN** its pipeline runs no job `release`, and the repository has no new tag

### Requirement: A push to master deploys within three minutes
The pipeline of a push to `master` SHALL be the job `release`, of plain sequential steps, and the job `analysis`
beside it. The job `release` SHALL be stopped and fail the moment it has run for three minutes, counted from the moment
a runner took it. It SHALL build no image: it publishes and deploys the image the merge group of its commit built.

#### Scenario: Pipeline: a push to master is deployed within three minutes
- **WHEN** the merge queue pushes a commit to `master`
- **THEN** the job `release`, the publication and the deployment included, completes within three minutes of the
  moment a runner took it

### Requirement: CI/CD is one file and ends within three minutes
All of CI/CD SHALL be `.github/workflows/ci.yaml`, with no script or action of this repository beside it. Every job
SHALL be stopped at three minutes and SHALL arm at its start a background deadline from `run_started_at` that kills the
active step at once when the three-minute limit arrives, so any run over 180 seconds from its event, runner wait
included, aborts immediately and fails within 180 seconds. Deployment SHALL require positive remaining time and stop by
180 s.

#### Scenario: Pipeline: a job that exceeds three minutes is stopped
- **WHEN** a run reaches the three-minute limit while a step of any job is still running
- **THEN** the active step is killed at once without waiting for it to finish, and the job and the run fail within 180 seconds

#### Scenario: Pipeline: a push reaches production within three minutes
- **WHEN** a commit is pushed to `master`
- **THEN** the job `release` ends within 180 seconds of the push, and production runs that commit

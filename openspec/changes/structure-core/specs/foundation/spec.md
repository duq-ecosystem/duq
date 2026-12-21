## REMOVED Requirements

### Requirement: Stack starts with one command

**Reason**: It names NATS and its port; the stack has no message broker. It leaves out the node port, the public
port and the service `edge`.

**Migration**: `The stack starts with one command` below, with both scenarios.

### Requirement: Unknown command-line arguments are rejected

**Reason**: It lists three forms of `duq`; the program has nine commands.

**Migration**: `A program runs only the commands it has` below, with the three scenarios.

### Requirement: The engine runtime is mounted into the core

**Reason**: The title says the opposite of the text: the runtime is mounted into the service `engine`, never into
the core.

**Migration**: `The engine runtime is mounted into the service engine` below, with the same text and scenario.

### Requirement: The core reads its configuration from the environment

**Reason**: It names two variables; the core reads more than twenty, and the requirement does not say what refuses
each.

**Migration**: `No variable has a default in code` and the four requirements of the core's variables below; the
three scenarios are kept under the first.

## MODIFIED Requirements

### Requirement: Container logs are bounded
Every service in `compose.yaml` SHALL write its log through the `json-file` driver with `max-size` 10m and `max-file`
5, so that the logs of one container never exceed 50 MB on disk.

#### Scenario: Container log limits are applied
- **GIVEN** the running stack of scenario "Stack starts from the example configuration"
- **WHEN** `docker inspect` is run on each of its containers
- **THEN** each reports log driver `json-file` with `max-size` equal to `10m` and `max-file` equal to `5`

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

### Requirement: Health checks are frequent only at start
Every service in `compose.yaml` that has a health check SHALL be checked every second during the first 60 seconds
after its container starts and every 30 seconds after that, and SHALL count as unhealthy after 3 consecutive failed
checks outside those first 60 seconds.

#### Scenario: Health check timing is applied
- **GIVEN** the stack started by `docker compose up -d --wait`
- **WHEN** the containers of the services `postgres` and `duq`, and of `engine` when it runs, are inspected
- **THEN** each reports a health check with interval 30 s, start period 60 s, start interval 1 s, timeout 5 s, and
  3 retries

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
- **THEN** its Postgres container, and its Caddy container when the service `edge` runs, run images of
  `ghcr.io/duq-ecosystem/mirror`

## ADDED Requirements

### Requirement: The stack starts with one command
With Docker and a `.env` that sets every variable of `.env.example`, `docker compose up -d --wait` SHALL start
Postgres and the core, the service `engine` when `COMPOSE_PROFILES` names `runtime` and the service `edge` when it
names `edge`, and SHALL exit with 0 only once each service with a health check is healthy. The core's HTTP, node and
public ports SHALL be published on `127.0.0.1` only, at `DUQ_HTTP_PORT`, `DUQ_NODES_PORT` and `DUQ_PUBLIC_PORT`;
`edge` alone publishes 80 and 443.

#### Scenario: Stack starts from the example configuration
- **GIVEN** the install directory of the production server, whose `.env` the install command made from
  `.env.example`, naming the image of the commit `H`
- **WHEN** `docker compose up -d --wait` is run there, and the node is running
- **THEN** the command exits with code 0
- **AND** `GET /health` returns 200 with `version` equal to `H`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with `version` equal to `H`
- **AND** `docker compose ps --format json` shows the three published ports of the core bound to `127.0.0.1` only,
  and no other published port but 80 and 443 of the service `edge` when it runs
- **AND** a text message of the owner in Telegram is answered, also after `docker compose down` followed by
  `docker compose up -d --wait`

#### Scenario: Stack refuses a missing variable
- **GIVEN** an environment file that equals `.env.example` without `DUQ_POSTGRES_PASSWORD`
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code and its output names `DUQ_POSTGRES_PASSWORD`
- **AND** no container of the project exists

### Requirement: A program runs only the commands it has
`duq` SHALL run the core without arguments, and otherwise the command its first argument names: `healthcheck`,
`login`, `install`, `pair`, `credential`, `node`, `engine`, `switch` or `deploy`. `duq-node` SHALL run the node, or
`install`. Another first argument SHALL end the program with `<program>: unknown command: <argument>`, and an
argument a command does not take with `<program>: unexpected argument: <argument>`, both with the exit code 1.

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
The core SHALL read `DUQ_HTTP_ADDR`, `DUQ_NODES_ADDR` and `DUQ_PUBLIC_ADDR`, each a `host:port` it listens on,
refused when it cannot be listened on; `DUQ_POSTGRES_DSN`, a connection string of pgx, refused when it does not
parse or the database does not answer; and `DUQ_STORE_KEY`, 64 hexadecimal digits. `DUQ_PUBLIC_URL` SHALL be
present, and empty or `https://<host>` without a path.

#### Scenario: Pipeline: A node address that is no address stops the core
- **GIVEN** a complete environment with `DUQ_NODES_ADDR=nowhere`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is one line that starts with `duq: DUQ_NODES_ADDR: `

### Requirement: The core reads its channel, its engine and its node
The core SHALL read `DUQ_DEFAULT_CHANNEL` and `DUQ_ENGINE`, each the name of a registered adapter;
`DUQ_ENGINE_TIMEOUT`, seconds above zero; `DUQ_NODE_NAME`, a name of the nodes' pattern; for an engine with a
runtime `DUQ_ENGINE_ADDR`, the `host:port` of the service `engine`; and for an engine without a runtime, which calls a model provider,
`DUQ_ENGINE_URL`, an absolute `http` or `https` address. A core whose engine has a runtime SHALL read neither
`DUQ_ENGINE_COMMAND` nor `DUQ_ENGINE_DIR`.

#### Scenario: Pipeline: An engine nobody registered stops the core
- **GIVEN** a complete environment with `DUQ_ENGINE=nobody`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is one line that starts with `duq: DUQ_ENGINE: `

#### Scenario: Pipeline: A node name outside the pattern stops the core
- **GIVEN** a complete environment with `DUQ_NODE_NAME=My.Node`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is one line that starts with `duq: DUQ_NODE_NAME: `

### Requirement: The core reads the bounds it gives the application
The core SHALL read, each an integer above zero, `DUQ_CONTEXT_LIMIT`, `DUQ_TOOLS_SEARCH_LIMIT`,
`DUQ_TOOLS_LISTING_LIMIT`, `DUQ_CONNECTORS_SEARCH_LIMIT`, `DUQ_CONNECTORS_TIMEOUT`,
`DUQ_CONNECTORS_SIGNIN_TIMEOUT`, `DUQ_CONNECTORS_TOOLS_LIMIT`, `DUQ_CONNECTORS_TEXT_LIMIT`,
`DUQ_CONNECTORS_RESULT_LIMIT` and `DUQ_CONNECTORS_BODY_LIMIT`; `DUQ_CONTEXT_KEEP_TURNS`, zero or more; and
`DUQ_MCP_REGISTRY_URL`, an absolute `http` or `https` address.

#### Scenario: Pipeline: A bound that is not above zero stops the core
- **GIVEN** a complete environment with `DUQ_CONNECTORS_TIMEOUT=0`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is `duq: DUQ_CONNECTORS_TIMEOUT: not above zero: 0`

#### Scenario: Pipeline: A count of kept turns below zero stops the core
- **GIVEN** a complete environment with `DUQ_CONTEXT_KEEP_TURNS=-1`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is `duq: DUQ_CONTEXT_KEEP_TURNS: below zero: -1`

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
after the name. The exit status SHALL be 0 without an error, the code of an error that carries one (2 for a
`--status` that cannot tell, for `switch` and `deploy` given wrong arguments; 130 for an interrupt), and 1
otherwise; a `--status` that answers no SHALL print nothing.

#### Scenario: Pipeline: A flag a command does not have is refused
- **WHEN** `duq pair --bogus` is called through the program's function
- **THEN** it returns 1 and standard error is `duq: flag provided but not defined: -bogus`

### Requirement: What is outside the process is opened in one file
`cmd/duq/outside.go` SHALL be the one place that names what the core opens outside its process: the pool of
Postgres, the HTTP transport of the channel and the engine, the transport of the connectors, whose dialer refuses an
address that is not public through `code.dny.dev/ssrf`, the path of the program, and the listener and the dialer of
the engine port. One function SHALL open the database and the store of secrets for the core and for every command.

#### Scenario: Pipeline: A database that cannot be opened stops the core with its error
- **GIVEN** a complete environment and an outside whose database fails to open
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that starts with `duq: `, and nothing listens

### Requirement: The inbound HTTP adapter owns the routes
`internal/api` SHALL import the standard library, `internal/connectors` and `internal/nodes`, and be imported only
by `cmd/duq`, which SHALL name no route. `Core(log *slog.Logger, ping func(context.Context) error, revision string,
nodes informer) http.Handler` SHALL serve `GET /health` and `GET /nodes/{name}`; `Public(log *slog.Logger,
publicURL string, signIns SignIns) http.Handler` SHALL serve `GET /oauth/client.json` and `GET /oauth/callback`.

#### Scenario: Pipeline: The handler of the core serves its two routes and no other
- **WHEN** the handler `Core` returns, built on nodes in memory without a node, is asked `GET /health`,
  `GET /nodes/ghost` and `GET /other`
- **THEN** it answers 200, 404 with `{"error":"node not found"}`, and 404, each with an `X-Request-Id`

### Requirement: The port of the sign-ins of the HTTP adapter
`api.SignIns` SHALL have `Authorize(state string, a connectors.Authorization) bool` and
`Refuse(state, code string) (reason string, known bool)`. Each SHALL give the sign-in of the state, once, what the
authorization server sent, and report whether the state was known; `Refuse` returns the text the browser is shown.
The lookup SHALL ask the nodes through `Info(ctx context.Context, name, requestID string) (nodes.Info, error)`.

#### Scenario: Pipeline: A refused sign-in shows the browser its reason
- **WHEN** the public handler receives a callback with a known state and the error `access_denied`
- **THEN** it answers 200 with `Not signed in: <the reason Refuse returned>. Return to the chat with Duq.`

### Requirement: The reader of a configuration struct
`internal/environment` SHALL offer `Lookup(environ []string)`, the lookup of `KEY=value` lines; `Parse[T any](lookup,
cfg *T) error`, which reads `cfg` by its `env` tags through `github.com/caarlos0/env/v11` and names every failed
variable; `Name`, the variable of a field by its tag, which every other error about a variable names; and
`Positive`, which refuses a value not above zero as `<variable>: not above zero: <value>`. It SHALL import
the standard library and that module.

#### Scenario: Pipeline: Every failed variable is named in one error
- **WHEN** a struct of two integer variables is read from a lookup that gives both a value that is no integer
- **THEN** the one error names both variables

### Requirement: The replacement of a file whole
`atomicfile.Write(path string, data []byte, mode fs.FileMode) error` SHALL write a temporary file beside the path,
give it the mode whatever the umask, sync it and rename it over the path; a failure SHALL leave the path untouched
and remove the temporary file. Every file Duq replaces SHALL be written by it. It is written by hand: 26 lines
against a new direct dependency.

#### Scenario: Pipeline: A write that fails leaves the older file and no other
- **GIVEN** a directory that holds a file, and a write to it that cannot rename over its path
- **WHEN** `Write` returns its error
- **THEN** the older file is as it was, and the directory holds no temporary file

### Requirement: The revision, the version and its notes
`internal/version` SHALL hold `Revision`, set by the linker; `Version()`, the text of the embedded `VERSION`;
`Since(dir fs.FS, current, last string) ([]Note, error)`: the notes `<version>.md` of `dir` after `last` up to
`current`, oldest first, or the note of `current` alone when `last` is empty or nothing is newer; and
`NotesSince(last)`, `Since` of the embedded notes and `Version()`. A version not of four parts, or `current` without
a note, SHALL be an error.

#### Scenario: Pipeline: The notes since a version are the newer ones, oldest first
- **GIVEN** notes of the versions `0.0.0.1`, `0.0.0.2` and `0.0.0.10`, and the current version `0.0.0.10`
- **WHEN** the notes since `0.0.0.1` are asked
- **THEN** they are those of `0.0.0.2` and `0.0.0.10`, in that order

### Requirement: What foundation stores
`migrations.Up(ctx context.Context, pool *pgxpool.Pool) error` SHALL apply, in order, every embedded file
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

### Requirement: The budget of foundation
Working code, blank lines and comment lines left out, SHALL be at most: `cmd/duq` 1 162 lines, `internal/api` 171,
`internal/environment` 90, `internal/atomicfile` 28, `internal/migrations` 22, `internal/version` 84. Tests SHALL
be at most: `cmd/duq` 810, `internal/api` 259, `internal/environment` 127, `internal/atomicfile` 47,
`internal/version` 80; the migrations are tested in `test/integration`.

#### Scenario: The packages of foundation are within their budget
- **GIVEN** the commit the production installation runs
- **WHEN** the lines of each of these packages are counted, blank lines and comment lines left out
- **THEN** none is above its number

## MODIFIED Requirements

### Requirement: Image is published from master
After every check passes on a push to `master`, the pipeline SHALL push the image it built before the tests to
`ghcr.io/duq-ecosystem/duq` under one tag, the full commit hash. The image SHALL contain the three programs,
`/usr/local/bin/duq`, `/usr/local/bin/duq-node` and `/usr/local/bin/duq-hub`, built for `linux/amd64` with the
commit hash.
Nothing SHALL be pushed from a pull request or from a run with a failed check. Only a release SHALL move the tag
`latest`.

#### Scenario: Pipeline: push to master publishes the image
- **WHEN** a commit with hash `H` is pushed to `master` and its checks pass
- **THEN** `ghcr.io/duq-ecosystem/duq:H` can be pulled without credentials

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

#### Scenario: The hub's stack runs the copies
- **WHEN** the hub's stack is started by `deploy/hub/compose.yaml`
- **THEN** its Caddy container runs an image of `ghcr.io/duq-ecosystem/mirror`

### Requirement: The stack starts with one command
With Docker and a `.env` that sets every variable of `.env.example`, `docker compose up -d --wait` SHALL start
Postgres and the core, and the service `engine` when `COMPOSE_PROFILES` names `runtime`, and SHALL exit with 0
only once each service with a health check is healthy. The core's HTTP and node ports SHALL be published on
`127.0.0.1` only, at `DUQ_HTTP_PORT` and `DUQ_NODES_PORT`; the stack SHALL publish no other port.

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
`duq` SHALL run the core without arguments, and otherwise the command its first argument names: `healthcheck`,
`login`, `install`, `pair`, `credential`, `node`, `engine`, `switch` or `deploy`. `duq-node` SHALL run the node, or
`install`. `duq-hub` SHALL run the hub and take no argument. Another first argument SHALL end the program with `<program>: unknown command: <argument>`, and an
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

### Requirement: The core reads where it listens and what it stores in
The core SHALL read `DUQ_HTTP_ADDR` and `DUQ_NODES_ADDR`, each a `host:port` it listens on,
refused when it cannot be listened on; `DUQ_POSTGRES_DSN`, a connection string of pgx, refused when it does not
parse or the database does not answer; and `DUQ_STORE_KEY`, 64 hexadecimal digits. It SHALL listen on no
third address.

#### Scenario: Pipeline: A node address that is no address stops the core
- **GIVEN** a complete environment with `DUQ_NODES_ADDR=nowhere`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is one line that starts with `duq: DUQ_NODES_ADDR: `

### Requirement: The inbound HTTP adapter owns the routes
`internal/api` SHALL import the standard library, `internal/programs` and `internal/nodes`, and be imported only by
`cmd/duq`, which SHALL name no route. The handler `Core` SHALL serve `GET /health` and `GET /nodes/{name}`, and
`internal/api` SHALL serve nothing else.

#### Scenario: Pipeline: The handler of the core serves its two routes and no other
- **WHEN** the handler `Core` returns, built on nodes in memory without a node, is asked `GET /health`,
  `GET /nodes/ghost` and `GET /other`
- **THEN** it answers 200, 404 with `{"error":"node not found"}`, and 404, each with an `X-Request-Id`

## REMOVED Requirements

### Requirement: The port of the sign-ins of the HTTP adapter

**Reason**: The core serves no callback: the browser returns to the hub, and a sign-in takes its outcome through
`connectors.Return` (`connector-sign-in`).
**Migration**: `api.SignIns`, `SignIns.Authorize` and `SignIns.Refuse` are deleted; the hub's `GET /oauth/callback`
is specified by `hub`.

## MODIFIED Requirements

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

`duq` SHALL run the core without arguments, and otherwise the command its first argument names: `healthcheck`,
`login`, `install`, `pair`, `credential`, `node`, `engine`, `packages`, `switch` or `deploy`. `duq-node` SHALL run
the node, or `install`. Another first argument SHALL end the program with `<program>: unknown command: <argument>`,
and an argument a command does not take with `<program>: unexpected argument: <argument>`, both with the exit code 1.

#### Scenario: Unknown core subcommand
- **WHEN** `duq frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq: unknown command: frobnicate`

#### Scenario: Unknown node subcommand
- **WHEN** `duq-node frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq-node: unknown command: frobnicate`

#### Scenario: Extra argument after healthcheck
- **WHEN** `duq healthcheck extra` is run
- **THEN** the exit code is 1 and standard error is `duq: unexpected argument: extra`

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

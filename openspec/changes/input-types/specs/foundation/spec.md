## MODIFIED Requirements

### Requirement: Stack starts with one command
With Docker installed and a `.env` file that sets every variable listed in `.env.example`, the command
`docker compose up -d --wait` SHALL start Postgres and the core, and the service `engine` when
`COMPOSE_PROFILES` is `runtime`, and SHALL return exit code 0 only after all of them report healthy. Only the core's
HTTP port, on `127.0.0.1:${DUQ_HTTP_PORT}`, and the core's node port, on `127.0.0.1:${DUQ_NODES_PORT}`,
SHALL be published on the host.

#### Scenario: Stack starts from the example configuration
- **GIVEN** the install directory of the production server, whose `.env` the install command made from
  `.env.example`, naming the image of the commit `H`
- **WHEN** `docker compose up -d --wait` is run there, and the node is running
- **THEN** the command exits with code 0
- **AND** `GET /health` returns 200 with `version` equal to `H`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with `version` equal to `H`
- **AND** `docker compose ps --format json` shows the core's HTTP port and the core's node port bound to
  `127.0.0.1` only, and no other published port
- **AND** a text message of the owner in Telegram is answered, also after `docker compose down` followed by
  `docker compose up -d --wait`

#### Scenario: Stack refuses a missing variable
- **GIVEN** an environment file that equals `.env.example` without `DUQ_POSTGRES_PASSWORD`
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code and its output names `DUQ_POSTGRES_PASSWORD`
- **AND** no container of the project exists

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

### Requirement: Processes stop on a termination signal
On `SIGTERM` or `SIGINT` the core SHALL stop accepting HTTP connections and node streams, cancel the requests in
progress, close its database connections, and exit with code 0. On the same signals the node SHALL close its
connection to the core and exit with code 0.

#### Scenario: Core stops on SIGTERM
- **GIVEN** a running core that has written the `listening` line
- **WHEN** it receives `SIGTERM`
- **THEN** it exits with code 0

#### Scenario: Node stops on SIGTERM
- **GIVEN** a running node that has written the `ready` line
- **WHEN** it receives `SIGTERM`
- **THEN** it exits with code 0

## REMOVED Requirements

### Requirement: Processes stay up while the bus is unreachable
**Reason**: The stack has no bus.
**Migration**: None.

### Requirement: Bus messages follow one contract
**Reason**: The stack has no bus; a message of a gRPC service is declared under `proto/` and checked by `The message contract is checked by tools`.
**Migration**: None.

### Requirement: Core reads its configuration from the environment
**Reason**: The core reads no address of a bus.
**Migration**: `The core reads its configuration from the environment` states the two variables that remain.

### Requirement: Core reports health
**Reason**: The health has no field of a bus.
**Migration**: `The core reports its health` states the two fields that remain.

## ADDED Requirements

### Requirement: The core reads its configuration from the environment
The core SHALL read `DUQ_HTTP_ADDR` and `DUQ_POSTGRES_DSN` from its environment at start. If one of
them is absent, empty, or cannot be parsed, or the HTTP address cannot be listened on, the core SHALL write one line
`duq: <error>` to standard error, where the error names the variable, and exit with code 1.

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

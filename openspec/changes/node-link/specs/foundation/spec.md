## MODIFIED Requirements

### Requirement: Stack starts with one command
With Docker installed and a `.env` file that sets every variable listed in `.env.example`, the command
`docker compose up -d --wait` SHALL start Postgres, NATS and the core, and the service `engine` when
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

### Requirement: Processes stay up while the bus is unreachable
The core SHALL NOT exit because the bus is unreachable, at start or later. It keeps trying to connect for as long as
it runs, with no limit on the number of attempts. The node does not connect to the bus; `node-link` states how it
stays up while the core is unreachable.

#### Scenario: Node connects when the bus appears
- **GIVEN** the core started with `DUQ_NATS_URL` pointing to a closed port, and a node connected to it
- **WHEN** a NATS server starts listening on that port
- **THEN** `GET /health` returns 200, and the node has stayed connected throughout

### Requirement: Bus messages follow one contract
Every message on the bus SHALL be the binary encoding of a Protobuf message declared under `proto/` in a package whose
last element is a version (`duq.inbox.v1`), and SHALL carry a non-empty header `Duq-Request-Id`. Subjects SHALL have
the form `duq.<domain>.<...>`, with every element matching `[a-z0-9-]+`. The bus carries no request and no reply.

#### Scenario: Request without an identifier is refused
- **WHEN** a message of the inbox subject without the header `Duq-Request-Id` is decoded
- **THEN** decoding fails with the error `missing Duq-Request-Id`

#### Scenario: Undecodable request is refused
- **WHEN** a message of the inbox subject with the bytes `0xFF 0xFF` and `Duq-Request-Id: 0123` is decoded
- **THEN** decoding fails with an error that starts with `cannot decode duq.inbox.v1.`

### Requirement: Processes stop on a termination signal
On `SIGTERM` or `SIGINT` the core SHALL stop accepting HTTP connections and node streams, cancel the requests in
progress, close its bus and database connections, and exit with code 0. On the same signals the node SHALL close its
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

### Requirement: Core looks up a node over the bus
**Reason**: The core reaches a node on the stream the node opened, not over the bus.
**Migration**: `GET /nodes/{name}` is specified by `The core looks up a connected node` of `node-link`.

### Requirement: Node lookup reports failures
**Reason**: The statuses of the lookup no longer come from the bus.
**Migration**: `GET /nodes/{name}` is specified by `The core looks up a connected node` of `node-link`.

## MODIFIED Requirements

### Requirement: Stack starts with one command
With Docker installed and a `.env` file that sets every variable listed in `.env.example`, the command
`docker compose up -d --wait` SHALL start Postgres, NATS, the gateway and the core, and the service `engine` when
`COMPOSE_PROFILES` is `runtime`, and SHALL return exit code 0 only after all of them report healthy. Only the core's
HTTP port, on `127.0.0.1:${DUQ_HTTP_PORT}`, and the gateway's node port, on `127.0.0.1:${DUQ_GATEWAY_NODE_PORT}`,
SHALL be published on the host.

#### Scenario: Stack starts from the example configuration
- **GIVEN** the install directory of the production server, whose `.env` the install command made from
  `.env.example`, naming the image of the commit `H`
- **WHEN** `docker compose up -d --wait` is run there, and the node is running
- **THEN** the command exits with code 0
- **AND** `GET /health` returns 200 with `version` equal to `H`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with `version` equal to `H`
- **AND** `docker compose ps --format json` shows the core's HTTP port and the gateway's node port bound to
  `127.0.0.1` only, and no other published port
- **AND** a text message of the owner in Telegram is answered, also after `docker compose down` followed by
  `docker compose up -d --wait`

#### Scenario: Stack refuses a missing variable
- **GIVEN** an environment file that equals `.env.example` without `DUQ_POSTGRES_PASSWORD`
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code and its output names `DUQ_POSTGRES_PASSWORD`
- **AND** no container of the project exists

### Requirement: Processes stay up while the bus is unreachable
The core and the gateway SHALL NOT exit because the bus is unreachable, at start or later. Each keeps trying to
connect for as long as it runs, with no limit on the number of attempts. The node does not connect to the bus;
`node-link` states how it stays up while the gateway is unreachable.

#### Scenario: Node connects when the bus appears
- **GIVEN** a gateway started with `DUQ_NATS_URL` pointing to a closed port, and a node connected to it
- **WHEN** a NATS server starts listening on that port
- **THEN** a bus request to the node's information subject is answered

### Requirement: Node reads its configuration from the environment
The node SHALL read `DUQ_NODE_NAME`, `DUQ_NODE_GATEWAY_ADDR` and `DUQ_NODE_KEY` from its environment at start. If one
of them is absent, empty, or cannot be parsed, `DUQ_NODE_NAME` does not match `^[a-z0-9]+(-[a-z0-9]+)*$`, or
`DUQ_NODE_KEY` is not 64 hexadecimal digits, the node SHALL write one line `duq-node: <error>` to standard error,
where the error names the variable, and exit with code 1.

#### Scenario: Node name with a forbidden character
- **GIVEN** `DUQ_NODE_NAME=my.node`
- **WHEN** the node is started
- **THEN** it exits with code 1
- **AND** standard error is one line that starts with `duq-node: ` and contains `DUQ_NODE_NAME`

#### Scenario: Node variable absent
- **GIVEN** an environment without `DUQ_NODE_GATEWAY_ADDR`
- **WHEN** the node is started
- **THEN** it exits with code 1
- **AND** standard error contains `DUQ_NODE_GATEWAY_ADDR`

#### Scenario: Pipeline: Node key of a wrong form
- **GIVEN** `DUQ_NODE_KEY=abc`
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error contains `DUQ_NODE_KEY` and does not contain `abc`

### Requirement: Node answers information requests
The node SHALL answer every `duq.node.v1.InfoRequest` the gateway sends on its stream with a
`duq.node.v1.InfoResponse` holding its name and build revision, after writing one JSON line with
`"msg":"info request"` and the field `request_id`. Each time the gateway has accepted its stream, the node SHALL
write to standard output one JSON line with `"msg":"ready"` and a field `name`.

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
- **GIVEN** the node installed as the service `duq-node` by `duq-node install` and a reachable gateway
- **WHEN** `systemctl restart duq-node` is run
- **THEN** the command returns once the node has written its `ready` line, and `systemctl is-active duq-node` prints
  `active`

#### Scenario: Node fails when the readiness socket is missing
- **GIVEN** a node started with `NOTIFY_SOCKET` set to a path where no socket exists and a reachable gateway
- **WHEN** the gateway accepts its stream
- **THEN** it exits with code 1 without writing a `ready` line, and standard error starts with `duq-node: `

### Requirement: Core looks up a node over the bus
`GET /nodes/{name}` SHALL check, in this order: `name` against the node name pattern (400 on mismatch); the bus
connection (503 when not established); then send one `InfoRequest` to `duq.node.<name>.info` with `Duq-Request-Id`
equal to the HTTP request's identifier. On an `InfoResponse` it SHALL return 200 with the body
`{"name":"<name>","version":"<version>"}`, both taken from the reply. The request has no timeout of its own. The
core stores nothing about nodes.

#### Scenario: Lookup of a connected node
- **GIVEN** the core and a node named `alpha` built with revision `R`, the node connected to the gateway, the gateway and the core connected to the same bus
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


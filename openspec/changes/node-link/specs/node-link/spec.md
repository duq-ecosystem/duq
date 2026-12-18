## Purpose

A node is Duq's hands on a machine. It connects to the gateway by itself and proves who it is with its own key; the
core reaches a node only through the gateway, and the bus has no door outside the stack.

## ADDED Requirements

### Requirement: A node connects to the gateway with its key
The node SHALL open one gRPC stream `duq.node.v1.LinkService.Connect` to the gateway at `DUQ_NODE_GATEWAY_ADDR`, naming
itself and presenting `DUQ_NODE_KEY`, and SHALL keep it. The gateway SHALL accept the stream only when the SHA-256 of
the key is the one kept in the store of secrets under `node/<name>`, and SHALL end any other with the status
`Unauthenticated`. A node whose key is refused SHALL write `duq-node: the gateway refused the node's key` to standard
error and exit with code 1.

#### Scenario: Deployment connects the node through the gateway
- **GIVEN** the production installation whose node was connected to the bus
- **WHEN** the pipeline deploys this change
- **THEN** the deployment succeeds, and `GET /nodes/<DUQ_NODE_NAME>` returns 200 with the version of the deployed
  commit
- **AND** `.env` holds `DUQ_NODE_KEY` and `DUQ_NODE_GATEWAY_ADDR` and no `DUQ_NODE_NATS_URL`, and the table `secrets`
  holds the row `node/<DUQ_NODE_NAME>`

#### Scenario: A node with another key is refused
- **GIVEN** the production installation
- **WHEN** a copy of the node program is run on the server with the node's name and a key of 64 zeros
- **THEN** it exits with code 1 and its standard error is `duq-node: the gateway refused the node's key`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` still returns 200

#### Scenario: Pipeline: A stream with a wrong key, an unknown name or an invalid name is refused
- **GIVEN** the link service on a store that holds the key's hash of the node `alpha`
- **WHEN** streams are opened as `alpha` with another key, as `beta` with any key, and as `Alpha.1`
- **THEN** each ends with the status `Unauthenticated`, and the service has subscribed to no subject

### Requirement: The core reaches a node through the gateway
For each connected node the gateway SHALL answer the bus requests on `duq.node.<name>.info` by sending the request to
the node on its stream, with the request's `Duq-Request-Id`, and returning the node's reply. For a name with no
connected node the gateway SHALL answer nothing. A newer stream of a name SHALL replace the older one. A request that
waits when the stream ends SHALL be answered with the header `Duq-Error: node disconnected`.

#### Scenario: Pipeline: A bus request is answered by the connected node
- **GIVEN** the link service and the node's client `alpha` built with revision `R`, joined in one process
- **WHEN** the service is handed a bus request of `duq.node.alpha.info` with the header `Duq-Request-Id: 0123`
- **THEN** the reply decodes as `InfoResponse` with `name` equal to `alpha` and `version` equal to `R`
- **AND** the node's standard output contains a JSON line with `msg` equal to `info request` and `request_id` equal
  to `0123`

#### Scenario: Pipeline: A name without a node has no responder
- **GIVEN** the link service with no connected node
- **THEN** it has subscribed to no subject, and after `alpha` connects and disconnects it has subscribed to
  `duq.node.alpha.info` once and removed that subscription

#### Scenario: Pipeline: A second stream of a name ends the first
- **GIVEN** a node `alpha` connected to the gateway
- **WHEN** a second stream is opened as `alpha` with the right key
- **THEN** the first stream ends, and a request of `duq.node.alpha.info` is answered once, by the second

#### Scenario: Pipeline: A request waiting at a disconnect gets an error
- **GIVEN** a stream of `alpha` that has received a request and not answered it
- **WHEN** the stream is closed
- **THEN** the request is answered with the header `Duq-Error: node disconnected`

### Requirement: The node comes back by itself
The node SHALL NOT exit because the gateway is unreachable or its stream ended for a reason other than a refused key.
It SHALL connect again for as long as it runs, by gRPC's own reconnection, and SHALL write the `ready` line each time
its stream is accepted.

#### Scenario: The node comes back after the gateway restarts
- **GIVEN** the production installation
- **WHEN** `docker compose restart gateway` is run
- **THEN** `systemctl is-active duq-node` prints `active` throughout, and `GET /nodes/<DUQ_NODE_NAME>` returns 200
  again once the gateway is healthy

#### Scenario: Pipeline: The node connects when the gateway appears
- **GIVEN** the node's client on a connection whose server is not serving yet
- **WHEN** the link service starts serving on it, and later ends the stream and serves again
- **THEN** the node writes the `ready` line each time, and does not exit

### Requirement: The gateway is given a node's key by a command
`duq-gateway node --name <name>` SHALL read the node's key from standard input to its end, cut one trailing line
break, and keep the SHA-256 of the key under `node/<name>` in the store of secrets, replacing an older one. It SHALL
refuse a key that is not 64 hexadecimal digits with `duq-gateway: the node's key is not 64 hexadecimal digits`, and a
name outside the node name pattern with `duq-gateway: invalid node name`, each with the exit code 1. It SHALL print
nothing.

#### Scenario: Pipeline: The gateway keeps the hash of a node's key
- **GIVEN** an empty store
- **WHEN** `duq-gateway node --name alpha` runs with a key of 64 hexadecimal digits on standard input
- **THEN** it exits with 0 and prints nothing, and the store holds under `node/alpha` the SHA-256 of the key and not
  the key

#### Scenario: Pipeline: A key of a wrong form is refused
- **WHEN** `duq-gateway node --name alpha` runs with `abc` on standard input
- **THEN** it exits with 1 and standard error is `duq-gateway: the node's key is not 64 hexadecimal digits`

### Requirement: The bus has no port on the host
`deploy/compose.yaml` SHALL NOT publish a port of NATS. The gateway's node port SHALL be published on
`127.0.0.1:${DUQ_GATEWAY_NODE_PORT}` and on no other host address. The node's program SHALL NOT link the bus.

#### Scenario: The bus has no port on the host
- **GIVEN** the production installation
- **WHEN** `docker compose ps --format json` is read, and a connection to `127.0.0.1:4222` is tried on the server
- **THEN** NATS has no published port, the connection is refused, and the gateway's node port is bound to
  `127.0.0.1` only

#### Scenario: Pipeline: The node does not import the bus
- **WHEN** the linter checks a file of `cmd/duq-node` that imports `internal/bus`
- **THEN** it fails

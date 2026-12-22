# node-link Specification

## Purpose

A node is Duq's hands on a machine. It connects to the core by itself and proves who it is with its own key; the
core reaches every node through one port, and the bus has no door outside the stack.

## Requirements

### Requirement: A node connects to the core with its key
The node SHALL open one gRPC stream `duq.node.v1.LinkService.Connect` to the core at `DUQ_NODE_CORE_ADDR`, naming
itself and presenting `DUQ_NODE_KEY`, and SHALL keep it. The core SHALL accept the stream only when the SHA-256 of
the key is the one kept in the store of secrets under `node/<name>`, and SHALL end any other with the status
`Unauthenticated`. A node whose key is refused SHALL write `duq-node: the core refused the node's key` to standard
error and exit with code 1.

#### Scenario: Deployment connects the node to the core
- **GIVEN** the production installation whose node was connected to the bus
- **WHEN** the owner has run the install command of this change
- **THEN** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with the version of the installed commit
- **AND** `.env` holds `DUQ_NODE_KEY` and `DUQ_NODE_CORE_ADDR` and no `DUQ_NODE_NATS_URL`, and the table `secrets`
  holds the row `node/<DUQ_NODE_NAME>`

#### Scenario: A node with another key is refused
- **GIVEN** the production installation
- **WHEN** a copy of the node program is run on the server with the node's name and a key of 64 zeros
- **THEN** it exits with code 1 and its standard error is `duq-node: the core refused the node's key`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` still returns 200

#### Scenario: Pipeline: A stream with a wrong key, an unknown name or an invalid name is refused
- **GIVEN** the link service on a store that holds the key's hash of the node `alpha`
- **WHEN** streams are opened as `alpha` with another key, as `beta` with any key, and as `Alpha.1`
- **THEN** each ends with the status `Unauthenticated`, and no node is connected

### Requirement: The core reaches a node through one port
The core SHALL ask a node only through the port `internal/nodes`, which SHALL send the request to the node on its
stream with the request's identifier and return the node's reply. For a name with no connected node it SHALL report
that the node is not connected. A newer stream of a name SHALL replace the older one. A request that waits when the
stream ends SHALL fail with the error `node disconnected`.

#### Scenario: Pipeline: A request is answered by the connected node
- **GIVEN** the link service and the node's client `alpha` built with revision `R`, joined in one process
- **WHEN** the information of `alpha` is asked with the request identifier `0123`
- **THEN** the answer has `name` equal to `alpha` and `version` equal to `R`
- **AND** the node's standard output contains a JSON line with `msg` equal to `info request` and `request_id` equal
  to `0123`

#### Scenario: Pipeline: A name without a node is not connected
- **GIVEN** the link service with no connected node
- **WHEN** the information of `alpha` is asked, and again after `alpha` has connected and disconnected
- **THEN** both report that the node is not connected

#### Scenario: Pipeline: A second stream of a name ends the first
- **GIVEN** a node `alpha` connected to the core
- **WHEN** a second stream is opened as `alpha` with the right key
- **THEN** the first stream ends, and a request to `alpha` is answered once, by the second

#### Scenario: Pipeline: A request waiting at a disconnect gets an error
- **GIVEN** a stream of `alpha` that has received a request and not answered it
- **WHEN** the stream is closed
- **THEN** the request fails with the error `node disconnected`

### Requirement: The core looks up a connected node
`GET /nodes/{name}` SHALL check `name` against the node name pattern (400), then ask the node for its information
with the HTTP request's identifier: 200 with `{"name":"<name>","version":"<version>"}` from the reply, 404 when the
node is not connected, 502 when it answers with an error or its stream ends. A status other than 200 SHALL have the
body `{"error":"<text>"}`. The request has no timeout of its own. The core stores nothing about nodes.

#### Scenario: Pipeline: Lookup of a connected node
- **GIVEN** the core's handler on nodes that hold `alpha` with the version `R`
- **WHEN** a client requests `GET /nodes/alpha`
- **THEN** the status is 200, the body is the JSON object `{"name":"alpha","version":"R"}`, and the node was asked
  with the identifier of the response header `X-Request-Id`

#### Scenario: Pipeline: Lookup with an invalid name
- **WHEN** a client requests `GET /nodes/Alpha.1`
- **THEN** the status is 400, the content type is `application/json`, and the body is the JSON object
  `{"error":"invalid node name"}`

#### Scenario: Pipeline: Lookup of an absent node
- **GIVEN** no connected node named `beta`
- **WHEN** a client requests `GET /nodes/beta`
- **THEN** the status is 404, the content type is `application/json`, and the body is the JSON object
  `{"error":"node not found"}`

#### Scenario: Pipeline: Lookup of a node that replies with an error
- **GIVEN** a node `gamma` that answers with the error `boom`
- **WHEN** a client requests `GET /nodes/gamma`
- **THEN** the status is 502 and the body is the JSON object `{"error":"node error: boom"}`

### Requirement: The node comes back by itself
The node SHALL NOT exit because the core is unreachable or its stream ended for a reason other than a refused key.
It SHALL connect again for as long as it runs, by gRPC's own reconnection and, after a stream the core ended, after
the pause of gRPC's default backoff, and SHALL write the `ready` line each time its stream is accepted.

#### Scenario: The node comes back after the core restarts
- **GIVEN** the production installation
- **WHEN** `docker compose restart duq` is run
- **THEN** `systemctl is-active duq-node` prints `active` throughout, and `GET /nodes/<DUQ_NODE_NAME>` returns 200
  again once the core is healthy

#### Scenario: Pipeline: The node pauses before it connects again
- **GIVEN** a core that ends every accepted stream at once with an error other than a refused key
- **WHEN** the node has connected three times, on a fake clock
- **THEN** the second and the third connection each came after a pause, the later pause not shorter than the base
  delay of gRPC's default backoff, and no connection came without one

#### Scenario: Pipeline: The node connects when the core appears
- **GIVEN** the node's client on a connection whose server is not serving yet
- **WHEN** the link service starts serving on it, and later ends the stream and serves again
- **THEN** the node writes the `ready` line each time, and does not exit

### Requirement: The core is given a node's key by a command
`duq node --name <name>` SHALL read the node's key from standard input to its end, cut one trailing line
break, and keep the SHA-256 of the key under `node/<name>` in the store of secrets, replacing an older one. It SHALL
refuse a key that is not 64 hexadecimal digits with `duq: the node's key is not 64 hexadecimal digits`, and a
name outside the node name pattern with `duq: invalid node name`, each with the exit code 1. It SHALL print
nothing.

#### Scenario: Pipeline: The core keeps the hash of a node's key
- **GIVEN** an empty store
- **WHEN** `duq node --name alpha` runs with a key of 64 hexadecimal digits on standard input
- **THEN** it exits with 0 and prints nothing, and the store holds under `node/alpha` the SHA-256 of the key and not
  the key

#### Scenario: Pipeline: A key of a wrong form is refused
- **WHEN** `duq node --name alpha` runs with `abc` on standard input
- **THEN** it exits with 1 and standard error is `duq: the node's key is not 64 hexadecimal digits`

#### Scenario: Pipeline: A node name of a wrong form is refused
- **WHEN** `duq node --name Alpha.1` runs with a key of 64 hexadecimal digits on standard input
- **THEN** it exits with 1 and standard error is `duq: invalid node name`, and the store holds nothing

### Requirement: The bus has no port on the host
`deploy/compose.yaml` SHALL NOT publish a port of NATS. The core's node port SHALL be published on
`127.0.0.1:${DUQ_NODES_PORT}` and on no other host address. The node's program SHALL NOT link the bus.

#### Scenario: The bus has no port on the host
- **GIVEN** the production installation
- **WHEN** `docker compose ps --format json` is read, and a connection to `127.0.0.1:4222` is tried on the server
- **THEN** NATS has no published port, the connection is refused, and the core's node port is bound to
  `127.0.0.1` only

#### Scenario: Nothing on the host puts an input into the inbox
- **GIVEN** the production installation
- **WHEN** a NATS client on the server publishes to `duq.inbox` at `127.0.0.1:4222` an input that names a user who is
  not the owner
- **THEN** the client cannot connect, the journal gains no event, and nobody receives a message

#### Scenario: Pipeline: The node does not import the bus
- **WHEN** the linter checks a file of `cmd/duq-node` that imports `internal/bus`
- **THEN** it fails

### Requirement: The node switches the engine at the core's request

Asked through the port `internal/nodes` to switch the engine, a node SHALL run `duq switch <engine>` of the directory
its own program lies in, giving it of its environment only `HOME` and `PATH`, and SHALL answer with nothing when it exits with 0, otherwise with what it wrote to its
standard error. The port SHALL report a name with no connected node as not connected and a stream that ends while
the request waits as `node disconnected`.

#### Scenario: Pipeline: A switch request is answered by the connected node
- **GIVEN** the link service and the node's client `alpha`, joined in one process, whose switch succeeds
- **WHEN** the switch of `alpha` to `claude` is asked with the request identifier `0123`
- **THEN** the request returns no error, the node's switch was called with `claude`
- **AND** the node's standard output contains a JSON line with `msg` equal to `engine switch request`, `request_id`
  equal to `0123` and `engine` equal to `claude`

#### Scenario: Pipeline: A switch that fails on the node returns its text
- **GIVEN** the link service and the node's client `alpha`, joined in one process, whose switch fails with `boom`
- **WHEN** the switch of `alpha` to `claude` is asked
- **THEN** the request fails with the node's error `boom`

#### Scenario: Pipeline: A switch asked of a name without a node is not connected
- **WHEN** the switch of a name with no connected node is asked
- **THEN** the request fails as not connected

#### Scenario: Pipeline: A switch that waits when the stream ends fails as disconnected
- **GIVEN** a node whose switch does not return
- **WHEN** the node's stream ends while the request waits
- **THEN** the request fails with `node disconnected`

#### Scenario: Pipeline: The switch is given only the home directory and the path
- **GIVEN** a node's environment with `HOME`, `PATH`, `DUQ_ENGINE` and `DUQ_NODE_KEY`
- **WHEN** the environment of the switch is computed
- **THEN** it holds `HOME` and `PATH` with their values and nothing else

### Requirement: The core's requests to a node are RPCs of one service

The node SHALL serve the gRPC service `NodeService` over a reverse tunnel it opens to the core with its name and its
key, and the core SHALL call that service as a client of the tunnel of the node's name. The core SHALL call
`Accepted` once a tunnel it accepted is open; the node SHALL send its readiness and log `ready` when it serves that
call. Every requirement of the link that names a stream SHALL hold of the tunnel's stream.

#### Scenario: Pipeline: An accepted tunnel is told to the node

- **WHEN** a node opens a tunnel with the name and the key the core keeps the hash of
- **THEN** the node's service is called `Accepted`, and the node sends its readiness once

#### Scenario: Pipeline: A tunnel with a wrong key is refused before it opens

- **WHEN** a node opens a tunnel with a key whose hash the core does not keep
- **THEN** the stream ends with the status Unauthenticated, and no call reaches the node

#### Scenario: Pipeline: A second tunnel of a name closes the first

- **WHEN** a second tunnel is accepted for a name that has one
- **THEN** the first is closed, and a request to that name is served over the second

#### Scenario: The node is connected and switches the engine over the tunnel

- **WHEN** the new version is deployed, and the owner chooses another engine by `/engine` and then the first again
- **THEN** the server's node is connected, and Duq answers on each chosen engine

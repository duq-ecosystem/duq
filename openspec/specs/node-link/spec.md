# node-link Specification

## Purpose

A node is Duq's hands on a machine. It connects to the core by itself and proves who it is with its own key; the
core reaches every node through one port, and the bus has no door outside the stack.

## Requirements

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

### Requirement: The node switches the engine at the core's request

Asked through the port `internal/nodes` to switch the engine, a node SHALL run `duq switch <engine>` of the directory
its own program lies in, giving it of its environment only `HOME` and `PATH`, and SHALL answer with nothing when it exits with 0,
otherwise with what it wrote to its standard error. The port SHALL report a name with no connected node as not connected and a stream that ends while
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
- **GIVEN** the built node `alpha` connected to the link, started with `HOME`, `PATH` and its own variables, beside a
  program `duq` that writes its environment to standard error and exits with 1
- **WHEN** the switch of `alpha` is asked
- **THEN** the request fails with the text of that environment, which holds `HOME` and `PATH` with the node's values
  and no other variable the node was started with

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

### Requirement: A node opens its tunnel to the core with its key

The node SHALL open one reverse tunnel of `grpctunnel` to the core at `DUQ_NODE_CORE_ADDR`, with the metadata
`duq-node-name` and `authorization: Bearer <DUQ_NODE_KEY>`, and keep it. The core SHALL accept it only when the name
matches the node name pattern and the SHA-256 of the key is the one kept under `node/<name>`, and SHALL end any
other with the status `Unauthenticated`. A refused node SHALL write `duq-node: the core refused the node's key` to
standard error and exit with code 1.

#### Scenario: The installed node is connected to the core
- **WHEN** the install command has run on the production server
- **THEN** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with the version of the installed commit
- **AND** `.env` holds `DUQ_NODE_KEY` and `DUQ_NODE_CORE_ADDR`, and the table `secrets` holds the row
  `node/<DUQ_NODE_NAME>`

#### Scenario: A copy of the node with another key is refused
- **GIVEN** the production installation
- **WHEN** a copy of the node program is run on the server with the node's name and a key of 64 zeros
- **THEN** it exits with code 1 and its standard error is `duq-node: the core refused the node's key`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` still returns 200

#### Scenario: Pipeline: A tunnel under another key, an unknown name or an invalid name is refused
- **GIVEN** the link on a store that holds the key's hash of the node `alpha`
- **WHEN** tunnels are opened as `alpha` with another key, as `beta` with any key, and as `Alpha.1`
- **THEN** each ends with the status `Unauthenticated`, and no node is connected

### Requirement: The core asks a node through the port nodes

The core SHALL ask a node only through `nodes.Nodes`, whose adapter calls the node's `NodeService` as a client of
the tunnel of the node's name. A name with no open tunnel SHALL be `nodes.ErrNotConnected`. A failure of the node's
handler SHALL be a `*nodes.RemoteError` with the handler's text, and a tunnel that ends while a request waits a
`*nodes.RemoteError` of the cause `node disconnected`. A context that ends first SHALL be the context's error.

#### Scenario: Pipeline: An information request is answered by the node of the name
- **GIVEN** the link and the node `alpha` of the revision `R`, joined in one process
- **WHEN** the information of `alpha` is asked with the request identifier `0123`
- **THEN** the answer has the name `alpha` and the version `R`
- **AND** the node has logged a JSON line with `msg` equal to `info request` and `request_id` equal to `0123`

#### Scenario: Pipeline: A name whose node went away is not connected
- **GIVEN** the link with no node
- **WHEN** the information of `alpha` is asked, and again after `alpha` has opened its tunnel and closed it
- **THEN** both fail with `nodes.ErrNotConnected`

#### Scenario: Pipeline: A request waiting when its tunnel ends fails as disconnected
- **GIVEN** a node `alpha` whose handler does not return
- **WHEN** the tunnel of `alpha` ends while a request to it waits
- **THEN** the request fails with a `*nodes.RemoteError` of the cause `node disconnected`

#### Scenario: Pipeline: A failure of the node's handler is a remote error with its text
- **GIVEN** a node `alpha` whose switch fails with `boom`
- **WHEN** the switch of `alpha` is asked
- **THEN** the request fails with a `*nodes.RemoteError` whose text is `boom`

### Requirement: The core's node port is bound to the loopback

The core's node port SHALL be published on `127.0.0.1:${DUQ_NODES_PORT}` and on no other address of the host, and
the stack SHALL run no message broker.

#### Scenario: The node port answers on the loopback only
- **GIVEN** the production installation
- **WHEN** `docker compose ps --format json` is read on the server
- **THEN** the core's node port is published on `127.0.0.1` only, and no service of the stack is a message broker

### Requirement: node-link is built of these packages

The capability SHALL be built of: `internal/nodes`, the port; `internal/nodes/link`, its adapter on the tunnels the
nodes open, the core's side; `internal/nodes/nodestest`, the port's contract and the nodes in memory;
`internal/node`, the node's application; `cmd/duq-node`, the node's composition root; and the service `NodeService`
of `proto/duq/node/v1/node.proto`, generated into `internal/gen`. `cmd/duq` registers the link's service on the
node listener and gives it the link's interceptor.

#### Scenario: Pipeline: The linter holds the imports of the packages of node-link
- **WHEN** the linter runs over the repository
- **THEN** each package named here has one strict rule of its own that allows exactly the imports its requirement
  below names, and the run is green

### Requirement: The packages internal/nodes and internal/nodes/link

`internal/nodes` SHALL import the standard library only and hold the port, its errors and the facts of a node's
name and key: `NamePattern`, `ValidName`, `KeyDigits`, `ValidKey` and `KeyHash`. `internal/nodes/link` SHALL import
the standard library, `internal/nodes`, `internal/secrets`, `internal/gen`, gRPC and `github.com/jhump/grpctunnel`,
and be imported only by `cmd/duq`. `internal/nodes/nodestest` SHALL be imported by test files only.

#### Scenario: Pipeline: The link is imported by the core's composition root alone
- **WHEN** a file outside `cmd/duq` imports `internal/nodes/link`, or a file that is not a test imports
  `internal/nodes/nodestest`
- **THEN** the linter refuses it

### Requirement: The packages internal/node and cmd/duq-node

`internal/node` SHALL hold the node's answers and the loop of its tunnel; it SHALL import the standard library
without `os`, `os/exec`, `net` and `syscall`, `internal/gen`, `internal/nodes`, gRPC, `grpctunnel` and
`github.com/cenkalti/backoff/v5`. `cmd/duq-node`, its one importer, SHALL hold the configuration, the connection, the
machine's side and the unit's installer; it imports `internal/node`, `internal/nodes`, `internal/environment`,
`internal/atomicfile` and `internal/version`.

#### Scenario: Pipeline: The node's composition root imports nothing of the core
- **WHEN** a file of `cmd/duq-node` imports a package of `internal` other than the five named here
- **THEN** the linter refuses it

### Requirement: The port Nodes

`internal/nodes` SHALL declare `Nodes` (`Info`, a node's name and version; `SwitchEngine`). Both SHALL return
`ErrNotConnected` for a name with no connected node, a `*RemoteError` for a node that answered with an error or went
away, and the context's error for an ended context; the request identifier is only logged. The port also declares
`ValidName`, `ValidKey` (64 hexadecimal digits), `KeyHash` (SHA-256, lowercase hexadecimal) and the tunnel's metadata
`NameHeader`, `KeyHeader`, `KeyScheme`.

#### Scenario: Pipeline: The link and the nodes in memory keep one contract
- **WHEN** the contract of `internal/nodes/nodestest` runs on the link with no tunnel and on the nodes in memory
- **THEN** on both, an information request and a switch of a name without a node fail with `ErrNotConnected`

### Requirement: The service NodeService

What crosses the tunnel SHALL be the gRPC service `duq.node.v1.NodeService`, served by the node and called by the
core; the tunnel's own messages are the library's, `grpctunnel.v1`. A failure of a call SHALL be its gRPC status:
the status `Unknown` with the text of the node's error. `request_id` SHALL be logged by the node and carry no
meaning on the wire. Its calls are `Accepted`, `Info` (the node's name and version) and `SwitchEngine` (an engine's
name).

#### Scenario: Pipeline: A change that breaks a message of the node's service fails the pipeline
- **WHEN** a field of `InfoResponse` is renumbered in `node.proto`
- **THEN** `buf breaking` against `master` fails

### Requirement: The ports Installation and Readiness of the node

`internal/node` SHALL declare `Installation` (`Switch`) and `Readiness` (`Ready`); `cmd/duq-node` implements both:
`Switch` by `duq switch <engine>` of the node program's directory, its error the program's standard error; `Ready`
by the datagram `READY=1` to `NOTIFY_SOCKET`, nothing when it is absent. A failed `Ready` SHALL end the node with
`readiness notification: <error>`. `node.Run` serves the tunnels and returns `ErrRefused` for a refused key.

#### Scenario: Pipeline: A node whose readiness fails ends with its error
- **GIVEN** the node's application with a readiness that fails with `no socket`
- **WHEN** the core accepts the node's tunnel
- **THEN** `Run` returns an error whose text is `readiness notification: no socket`, and opens no second tunnel

### Requirement: What node-link stores

The capability SHALL have no table. The core keeps of a node one secret, `node/<name>`, the lowercase hexadecimal
SHA-256 of the node's key, written by `duq node --name <name>` and read at every tunnel; the key is kept only in
`.env`, as `DUQ_NODE_KEY`. The node's installer writes the unit `/etc/systemd/system/duq-node.service` (mode `0644`)
through `internal/atomicfile`. Which nodes are connected is kept in the core's memory only: after a restart the
nodes open their tunnels again.

#### Scenario: A restart of the core keeps nothing of the connected nodes
- **GIVEN** the production installation
- **WHEN** `docker compose restart duq` is run, and the node has opened its tunnel again
- **THEN** `GET /nodes/<DUQ_NODE_NAME>` returns 200, and the database holds of the node only the row
  `node/<DUQ_NODE_NAME>` of the table `secrets`, unchanged

### Requirement: The variables of node-link

The node SHALL refuse to start without `DUQ_NODE_NAME` (the node name pattern), `DUQ_NODE_KEY` (64 hexadecimal
digits) and `DUQ_NODE_CORE_ADDR` (host and port), naming the variable; it reads `NOTIFY_SOCKET`, which systemd sets.
The core SHALL read `DUQ_NODES_ADDR` (a listen address, never empty); the stack refuses an unset `DUQ_NODES_PORT`.
`duq-node install` SHALL refuse an `--env-file` that is absent, relative or no regular file. No variable has a
default in code.

#### Scenario: Pipeline: A node without one of its variables does not start
- **WHEN** the node runs without `DUQ_NODE_CORE_ADDR`, with the name `Alpha.1`, and with the key `abc`
- **THEN** each run exits with 1 and one line on standard error that names the variable

### Requirement: The libraries of node-link

The capability SHALL use `google.golang.org/grpc` (the connection, the statuses, the metadata),
`github.com/jhump/grpctunnel` (the reverse tunnel and its client),
`google.golang.org/protobuf` with Buf (the messages), `github.com/cenkalti/backoff/v5` (the pauses between tunnels,
by the numbers of gRPC's `backoff.DefaultConfig`) and `github.com/caarlos0/env/v11` under `internal/environment`.
By hand, on purpose: the readiness datagram, one write to a socket, and the unit's text.

#### Scenario: Pipeline: The pause of the node stops growing at the ceiling of the backoff
- **GIVEN** a core that refuses no key and ends every tunnel before it accepts it
- **WHEN** the node has opened twenty tunnels, on a fake clock
- **THEN** no pause between two tunnels is longer than the maximal delay of gRPC's default backoff with its jitter

### Requirement: A node that fails its acceptance is logged

When a node fails the call `Accepted` of a tunnel the core accepted, the core SHALL log one record at the level
error, `node not accepted`, with the attributes `node`, the node's name, and `error`, and SHALL close the tunnel.

#### Scenario: Pipeline: A node that fails the acceptance is logged and its tunnel is closed

- **GIVEN** a node `alpha` whose service fails `Accepted` with `readiness notification: no socket`
- **WHEN** it opens a tunnel with the key the core keeps the hash of
- **THEN** the core logs one record at the level error, `node not accepted`, with `node` `alpha` and an `error` that
  holds that text, the tunnel is closed, and a request to `alpha` fails as to a node that is not connected

# node-link Specification

## Purpose

A node is Duq's hands on a machine. It connects to the core by itself and proves who it is with its own key; the
core reaches every node through one port.

## Requirements

### Requirement: The core looks up a connected node
`GET /nodes/{name}` SHALL read `name` as a `nodes.Name` (400 when it is none), then ask the port `nodes.Nodes` for
the node's version with the HTTP request's identifier: 200 with `{"name":"<name>","version":"<version>"}`, the name
being the one asked; 404 when the node is not connected; 502 when it answers with an error or its tunnel ends. A
status other than 200 SHALL have the body `{"error":"<text>"}`. The request has no timeout of its own. The core
stores nothing about nodes.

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

The core SHALL ask a node only through `nodes.Nodes`, whose adapter calls the node's `NodeService` over the tunnel of
the node's name. No open tunnel, at the call or by the status `Unavailable`, SHALL be `nodes.ErrNotConnected`. A
tunnel that ends while a request waits, the status `Canceled`, SHALL be a `*nodes.RemoteError` of the cause
`node disconnected`. Every other status SHALL be a `*nodes.RemoteError` with the status's text. A context that ends
first SHALL be the context's error.

#### Scenario: Pipeline: An information request is answered by the node of the name
- **GIVEN** the link and the node `alpha` of the revision `R`, joined in one process
- **WHEN** the version of `alpha` is asked with the request identifier `0123`
- **THEN** the answer is `R`
- **AND** the node has logged a JSON line with `msg` equal to `info request` and `request_id` equal to `0123`

#### Scenario: Pipeline: A name whose node went away is not connected
- **GIVEN** the link with no node
- **WHEN** the version of `alpha` is asked, and again after `alpha` has opened its tunnel and closed it
- **THEN** both fail with `nodes.ErrNotConnected`

#### Scenario: Pipeline: A request waiting when its tunnel ends fails as disconnected
- **GIVEN** a node `alpha` whose handler does not return
- **WHEN** the tunnel of `alpha` ends while a request to it waits
- **THEN** the request fails with a `*nodes.RemoteError` of the cause `node disconnected`

#### Scenario: Pipeline: A failure of the node's handler is a remote error with its text
- **GIVEN** a node `alpha` whose switch fails with `boom`
- **WHEN** the switch of `alpha` is asked
- **THEN** the request fails with a `*nodes.RemoteError` whose text is `boom`

#### Scenario: Pipeline: A call the node does not serve is the node's answer, not a disconnect
- **GIVEN** the link and a node `alpha` whose service does not implement `SwitchEngine`, joined in one process
- **WHEN** the switch of `alpha` is asked
- **THEN** the request fails with a `*nodes.RemoteError` whose text holds `not implemented` and is not
  `node disconnected`, and a version request to `alpha` after it is answered

### Requirement: The core's node port is bound to the loopback

The core's node port SHALL be published on `127.0.0.1:${DUQ_NODES_PORT}` and on no other address of the host, and
the stack SHALL run no message broker.

#### Scenario: The node port answers on the loopback only
- **GIVEN** the production installation
- **WHEN** `docker compose ps --format json` is read on the server
- **THEN** the core's node port is published on `127.0.0.1` only, and no service of the stack is a message broker

### Requirement: node-link is built of these packages

The capability SHALL be built of `internal/nodes`, the port; `internal/nodes/link`, its adapter;
`internal/nodes/nodestest`, the contract and the nodes in memory; `internal/tunnel`; `pkg/node`, the shared node
library; `pkg/node/local`, its local host/TLS helpers; `internal/node/host`, its side of the machine; `cmd/duq-node`;
and `NodeService` of `proto/duq/node/v1/node.proto`. `cmd/duq` SHALL register the link's service on the node listener
with the link's interceptor.

#### Scenario: Pipeline: The linter holds the imports of the packages of node-link
- **WHEN** the linter runs over the repository
- **THEN** each package named here has one strict rule of its own that allows exactly the imports its requirement
  below names, and the run is green

### Requirement: The packages internal/nodes and internal/nodes/link

`internal/nodes` SHALL import the standard library only and hold the port, its errors, `KeyDigits`, `Name` and
`Key`. `internal/nodes/link` SHALL import the standard library, `internal/nodes`, `internal/secrets`,
`internal/tunnel`, `internal/gen`, gRPC and `grpctunnel`, take `secrets.Store`, declare no interface and keep no
registry of tunnels; only `cmd/duq` and the tests of `pkg/node` SHALL import it, and only test files
`internal/nodes/nodestest`.

#### Scenario: Pipeline: The link is imported by the core's composition root alone
- **WHEN** a file outside `cmd/duq`, a test of `internal/api` among them, imports `internal/nodes/link`, or a file
  that is not a test imports `internal/nodes/nodestest`
- **THEN** the linter refuses it

### Requirement: The port Nodes

`internal/nodes` SHALL declare `Nodes`:
`Version(ctx context.Context, name Name, requestID string) (string, error)`, the version the node of the name runs,
and `SwitchEngine(ctx context.Context, name Name, requestID, engine string) error`. Both SHALL return
`ErrNotConnected` for a name with no connected node, a `*RemoteError` for a node that answered with an error or went
away, and the context's error for an ended context. The request identifier is only logged by the node.

#### Scenario: Pipeline: The link and the nodes in memory keep one contract
- **WHEN** `nodestest.Contract` runs on the link, with nodes joined to it in the test's process, and on the nodes in
  memory
- **THEN** on both: a name without a node is `ErrNotConnected` for each method; a connected node answers its version
  and switches; a node that fails with `boom` is a `*RemoteError` of that text for each method; a node taken away is
  `ErrNotConnected`; a request waiting when its node is taken away is a `*RemoteError` of the cause
  `node disconnected`, whose text is that cause alone; and a context ended before the call is the context's error,
  for a name with a node and for a name without one, as is a context that ends while its request waits

### Requirement: The service NodeService

What crosses the tunnel SHALL be the gRPC service `duq.node.v1.NodeService`, served by the node and called by the
core; the tunnel's own messages are the library's, `grpctunnel.v1`. A failure of a call SHALL be its gRPC status:
the status `Unknown` with the text of the node's error. `request_id` SHALL be logged by the node and carry no
meaning on the wire. Its calls are `Accepted`, `Info` (the node's name and version) and `SwitchEngine` (an engine's
name).

#### Scenario: Pipeline: A change that breaks a message of the node's service fails the pipeline
- **WHEN** a field of `InfoResponse` is renumbered in `node.proto`
- **THEN** `buf breaking` against `master` fails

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

### Requirement: A node switches the engine when the core asks

Asked through the port `internal/nodes` to switch the engine, a node SHALL run `duq switch <engine>` of the directory
its own program lies in, and SHALL answer with nothing when it exits with 0,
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

### Requirement: A node's key is a value of the port

`internal/nodes` SHALL declare `Key`, built only by `ParseKey(text string) (Key, error)`, which refuses a text that
is not `KeyDigits` hexadecimal digits with `ErrInvalidKey`, `the node's key is not 64 hexadecimal digits`.
`Key.Text` SHALL return the text and `Key.Hash` the lowercase hexadecimal SHA-256 of it, what the store keeps of a
key. No other code SHALL check a key or hash one.

#### Scenario: Pipeline: A key of another form is no key
- **WHEN** `ParseKey` is given 64 hexadecimal digits, `abc`, 64 letters `g`, and the empty text
- **THEN** it returns a key whose `Text` is the first and whose `Hash` is the SHA-256 of it, and `ErrInvalidKey` for
  the other three

### Requirement: A node's name is a value of the port

`internal/nodes` SHALL declare `Name`, built only by `ParseName(text string) (Name, error)`, which refuses a text
outside `^[a-z0-9]+(-[a-z0-9]+)*$` with `ErrInvalidName`; `Name.String` returns the text. `Name` and `Key` SHALL
each have `UnmarshalText`, their parser, so that a variable of a configuration struct is read into the value and a
refusal names the variable. No other code SHALL check a name.

#### Scenario: Pipeline: A name and a key are read from a variable
- **WHEN** the node's program is called through its function with `DUQ_NODE_NAME=Alpha.1`, and again with a valid
  name and `DUQ_NODE_KEY=abc`
- **THEN** the first ends with 1 and `duq-node: DUQ_NODE_NAME: invalid node name`, the second with 1 and
  `duq-node: DUQ_NODE_KEY: the node's key is not 64 hexadecimal digits`, and neither line holds the key

#### Scenario: The server's node is connected under its name after the values
- **GIVEN** the production installation after the deployment of this change
- **WHEN** `GET /nodes/<DUQ_NODE_NAME>` is asked on the server, and the owner sends `/engine`, chooses another
  engine, sends `hello`, and chooses the first engine again
- **THEN** the lookup returns 200 with the name asked and the version of the deployed commit, and Duq answers
  `hello` on the chosen engine

### Requirement: The node's application is given two functions of the machine
`node.Run` SHALL take `node.Node`, the node's `node.Name`, the revision, the log and two functions `cmd/duq-node`
gives of `internal/node/host`, the switch of the engine and the readiness, for which `pkg/node` SHALL declare no
interface; and the `node.Key`, returning `ErrRefused` for a refused one. `Run` SHALL build the service itself, with
its context and the stop of it; the service SHALL not be exported. A failed readiness SHALL end the node with
`readiness notification: <error>`.

#### Scenario: Pipeline: A node whose readiness fails ends with its error
- **GIVEN** the node's application with a readiness that fails with `no socket`
- **WHEN** the core accepts the node's tunnel
- **THEN** `Run` returns an error whose text is `readiness notification: no socket`, and opens no second tunnel

### Requirement: A switch lives as long as the node

A node SHALL run a switch it is asked for in the context of its own run: the end of the request, of the tunnel or
of the core SHALL NOT end the switch, and the node's stop SHALL. The node SHALL answer the request with the outcome
of the switch, and SHALL log that outcome when the switch returns: `engine switched`, or `engine not switched` with
`error`, each with `request_id` and `engine`.

#### Scenario: A switch from the chat is ended in the node's log
- **GIVEN** the production installation on `antigravity`, with `claude` signed in before
- **WHEN** the owner presses `claude` under the answer to `/engine`, and after `Engine: claude` the journal of the
  unit of the node is read on the server
- **THEN** it holds, after the line `engine switch request` of that press, a JSON line with `msg` equal to
  `engine switched` and `engine` equal to `claude`

#### Scenario: Pipeline: A switch goes on when its tunnel ends
- **GIVEN** the node's application `alpha` joined in one process to a core, and a switch that waits
- **WHEN** the switch of `alpha` to `two` is asked with the request identifier `0123`, and the core ends
- **THEN** the request fails, the node logs `disconnected`, and the context of the switch has not ended
- **AND** when the switch returns, the node logs a JSON line with `msg` equal to `engine switched`, `request_id`
  equal to `0123` and `engine` equal to `two`

#### Scenario: Pipeline: A node that stops ends its switch
- **GIVEN** the node's application `alpha` connected to the link, and a switch that returns when its context ends
- **WHEN** the switch of `alpha` is asked, and the node is stopped
- **THEN** the context of the switch ends as canceled, and the request fails

#### Scenario: Pipeline: A switch that fails is logged by the node
- **GIVEN** the node's application `alpha` connected to the link, whose switch fails with `boom`
- **WHEN** the switch of `alpha` to `two` is asked with the request identifier `0123`
- **THEN** the node logs a JSON line with `msg` equal to `engine not switched`, `request_id` equal to `0123`,
  `engine` equal to `two` and `error` equal to `boom`

### Requirement: internal/node/host is the node's side of the machine
`internal/node/host` SHALL hold the node's host operations (`Installation`, `Readiness`, `InstallUnit`, `HudServer`, `LocalFiles`, `LocalActions`). `cmd/duq-node` and `pkg/node/local` SHALL be its only importers; `pkg/node` SHALL NOT import it. Of this module it SHALL import only `internal/atomicfile`, `internal/programs`, `internal/gen/duq/client/v1`, and `internal/gen/duq/client/v1/clientv1connect`, using `connectrpc.com/connect`, `google.golang.org/protobuf`, and `github.com/coder/websocket`.

#### Scenario: Pipeline: The node's application cannot import its side of the machine
- **WHEN** a file of `pkg/node`, or a file outside `cmd/duq-node` and `pkg/node/local`, imports `internal/node/host`
- **THEN** the linter refuses it

#### Scenario: The unit of the node is installed and started as before the move
- **GIVEN** the production server
- **WHEN** the install command of `README.md` is run again
- **THEN** `systemctl is-active duq-node` prints `active`, the unit file names the node's program and the `.env` of
  the install directory, and the journal of the unit holds a `ready` line written after the command

### Requirement: Node connections use ECDSA P-256 TLS with SPKI pinning and persist node capabilities

`DUQ_NODES_PORT` (`9090`) SHALL serve gRPC over TLS using an ECDSA P-256 certificate stored under `secrets.NodesTLS()` (`tls/nodes`). `duq-node` SHALL pin the core's certificate SPKI SHA-256 digest via `DUQ_NODE_TLS_PIN` (with no system-CA fallback). Upon accepting a node tunnel, `link.Link` SHALL persist `version`, `audio_in`, `audio_out`, `wake_word`, and `last_seen_at` into Postgres table `nodes` (`0011_voice.sql`).

#### Scenario: Pipeline: Node rejects mismatched SPKI pin
- **GIVEN** a core serving TLS on `bufconn`/loopback with cert A and `duq-node` configured with `DUQ_NODE_TLS_PIN` of cert B
- **WHEN** `duq-node` dials the core
- **THEN** the TLS handshake fails before any metadata or node key is sent

### Requirement: Authenticated node audio streams proxy transparently to P-7

`P-1` SHALL serve `duq.node.v1.NodeVoiceService/Stream(stream AudioUp) returns (stream AudioDown)` on `DUQ_NODES_PORT`. After authenticating `duq-node-name` and `authorization: Bearer <node_key>`, `P-1` SHALL overwrite `AudioUp.node` with the authenticated node name and proxy frames directly to `P-7` (`VoiceService.Stream`) without decoding Opus frames.

#### Scenario: Pipeline: NodeVoiceService overwrites spoofed node name before forwarding to P-7
- **GIVEN** an authenticated node `"kitchen"` sending `AudioUp{node: "spoofed"}`
- **WHEN** `NodeVoiceService.Stream` forwards the frame to `VoiceService.Stream`
- **THEN** `P-7` receives `AudioUp{node: "kitchen"}`

### Requirement: Link closes node audio stream when P-7 closes upstream

When `P-7` (`VoiceService.Stream`) closes or errors on its side of `NodeVoiceService.Stream`, `link.Link` SHALL immediately cancel the proxy context and return from `Stream` so the node detects the disconnect without waiting for an uplink frame.

#### Scenario: Pipeline: NodeVoiceService closes node stream when P-7 closes upstream
- **GIVEN** an authenticated node holding an open, idle `NodeVoiceService.Stream`
- **WHEN** `P-7` closes its upstream `VoiceService.Stream`
- **THEN** the node's `Stream.Recv()` returns an error immediately without waiting for the node to send an `AudioUp` frame

### Requirement: duq-node natively runs PipeWire AEC audio, Opus, and ONNX wake-word when configured

When `DUQ_NODE_WAKE_DIR` is non-empty, `duq-node` SHALL require PipeWire AEC devices, load `libopus.so.0` and ONNX wake-word models, report `audio_in=true`, `audio_out=true`, and `wake_word=true` in `NodeService.Info`, and maintain `NodeVoiceService.Stream` with pre-roll, 30s active window, `CONTROL_HOLD`/`RESUME`/`CLEAR`/`START_MIC`, and `ack_down_seq`. When `DUQ_NODE_WAKE_DIR` is empty, `duq-node` SHALL run headless with zero audio dependencies.

#### Scenario: Pipeline: Node reports voice capabilities and handles wake-word and barge-in controls
- **GIVEN** a `node.Node` configured with a `Voice` device joined to `link.Link`
- **WHEN** the core calls `NodeService.Info`, the wake detector triggers, and the server sends `CONTROL_HOLD`, `CONTROL_RESUME`, `CONTROL_CLEAR`, and `CONTROL_START_MIC`
- **THEN** `InfoResponse` reports `audio_in=true`, `audio_out=true`, and `wake_word=true`, the node flushes its pre-roll buffer with `wake_score > 0`, and `CONTROL_CLEAR` flushes the player immediately

### Requirement: A paired node carries an optional user display title

`duq node --name <name> --title <title>`, `SetTitle`, and `ClientService.RenameNode` SHALL trim whitespace and persist `title` on the `nodes` row for `<name>`. `duq-node` SHALL read optional `DUQ_NODE_TITLE` and report trimmed `title` in `NodeService.InfoResponse.title`. On tunnel acceptance, `link.Link` SHALL pass `InfoResponse.title` to `nodes.Store.Upsert`, which SHALL set `nodes.title` only when `nodes.title` is currently empty so owner renames persist across reconnects.

#### Scenario: Pipeline: Paired node user title is stored and preserved across reconnects
- **GIVEN** a `nodes.Store` row for `alpha` with `title` set via `SetTitle`
- **WHEN** `Upsert` runs with `Title == ""` or an older `Title` on reconnect
- **THEN** the existing non-empty `nodes.title` is preserved, while `SetTitle` updates it explicitly

### Requirement: Complete paired node lifecycle: invite, one-command install, upgrade, and removal

Duq SHALL provide 15-minute single-use node invites (`/node-install/{token}` assets non-consuming on `GET`, atomic one-time `POST /claim` on `DUQ_CLIENT_ORIGIN`), `duq-node` lifecycle commands (`install --user`, `upgrade`, `uninstall`), remote `Upgrade` with SHA-256-verified `DownloadBinary`, and node removal that revokes `secrets.Node(name)`, deletes the `nodes` row, and disconnects active tunnels and streams while protecting the local server node.

#### Scenario: Pipeline: Node invite script does not burn token on GET and claims once on POST
- **GIVEN** a valid invite created for a node
- **WHEN** `GET /node-install/{token}` is requested twice, then `POST /node-install/{token}/claim` twice
- **THEN** both `GET`s return the installer script, the first `POST` returns credentials and TLS pin, and the second `POST` fails

#### Scenario: Pipeline: Remote node upgrades binary over tunnel with SHA-256 verification
- **GIVEN** a connected node joined to `link.Link` serving a binary via `NodeUpdateService.DownloadBinary`
- **WHEN** `link.Upgrade` requests `Upgrade`
- **THEN** the node downloads and verifies SHA-256 and the signature, calls `ReplaceExecutable` with the binary bytes, and exits cleanly so the service manager restarts it

#### Scenario: Pipeline: Removing a paired node revokes its secret and disconnects its tunnel
- **GIVEN** a connected non-local node with a stored key hash and `nodes` row
- **WHEN** `nodes_remove` or `RemoveNode` removes it
- **THEN** `secrets.Node(name)` is deleted, the `nodes` row is deleted, and `Disconnect` closes its active tunnel

### Requirement: A node takes only a program the project signed

An upgrade of `duq-node`, remote or by `duq-node upgrade`, SHALL replace the program only with one that is signed by the project's release key for the version it comes with.

#### Scenario: Pipeline: A node refuses a program the project did not sign
- **GIVEN** a core that serves a binary with a matching SHA-256 and with no signature, or with the signature of another version
- **WHEN** `node.DownloadAndVerify` downloads it, for `Upgrade` or for `duq-node upgrade`
- **THEN** it fails with `duq-node of "<version>" is not signed by the project's release key`, and the program of the node is unchanged

### Requirement: Client nodes exclude server host operations
`duq` SHALL serve `NodeService`, `NodeVoiceService`, and `NodeUpdateService` on `DUQ_NODES_ADDR` (`:9090`, TLS 1.3 with SPKI pinning) exclusively for paired client devices, without `SwitchEngine` or `local` server-node flags.

#### Scenario: Client nodes no longer carry SwitchEngine or local server flag
- **WHEN** client nodes connect to `:9090` or are listed via `nodes.Manager`
- **THEN** they represent paired client devices only
- **AND** server-side engine switching is handled by `nest`

### Requirement: Every paired node has an immutable UUID, display title, and Duq-visible description

Every paired node and invite SHALL carry an immutable UUID `id`, optional `title`, and `description`. `nodes.Manager` SHALL generate and preserve `id`, resolve nodes by `name` or `id`, include them in `nodes_list`, and pass `DUQ_CLIENT_ORIGIN` and `DUQ_NODE_ID` on claim. `internal/agent` SHALL format `Parts.NodeLabel` in `[channel: node/<name> (...), modality: voice]`.

#### Scenario: Pipeline: Node invite generates immutable UUID, persists description, and resolves by ID or name
- **WHEN** `nodes.Manager.Invite` creates an invite with a title and description, `Claim` runs, `SetMeta` updates description, and `Rename`/`Remove` is called with the node's UUID
- **THEN** `InviteOffer.ID` is a valid UUID preserved across reinstalls, `Claim` outputs `DUQ_CLIENT_ORIGIN` and `DUQ_NODE_ID`, `nodes_list` shows `id`, `title`, and `description`, and UUID lookups resolve to the node

#### Scenario: Pipeline: Agent turn metadata includes node title and description
- **GIVEN** an `agent.Agent` configured with `NodeLabel` returning `"Ноутбук — Рабочий ноутбук"` for `"laptop"`
- **WHEN** a voice turn arrives from `node: "laptop"`
- **THEN** `messageSeen()` formats `[channel: node/laptop (Ноутбук — Рабочий ноутбук), modality: voice]`

### Requirement: Cross-platform ambient Duck HUD and system tray in duq-node

`internal/node/host` and `internal/node/voice` SHALL serve a token-authenticated loopback HUD over HTTP and WebSocket (`/<token>/ws` on `127.0.0.1:0`), stream `ClientService.WatchActivity` (`conversationOnly: true`) with `Authorization: node <id-or-name>:<key>`, expose mute, Push-to-Talk, and pointer dragging via `node.VoiceController`, and render an English, draggable, translucent Duck chat overlay and monochrome tray on Linux and Windows, falling back cleanly without a display.

#### Scenario: Pipeline: HUD loopback server enforces token auth, streams SSE state, and proxies unified history
- **WHEN** requests hit the loopback HUD server with an invalid token, then valid token for `/`, `/events`, `/ws`, `/action`, and `/history`
- **THEN** unauthenticated paths return 404/403, `/events` and `/ws` stream live state and `WatchActivity` history updates, `/action` and `/ws` trigger Push-to-Talk, Mute, and `Drag`, and `/history` sends `Authorization: node <id-or-name>:<key>` and `conversationOnly: true` to `ClientService/ListActivity`

#### Scenario: Pipeline: Node HUD falls back cleanly in headless environments
- **WHEN** `duq-node` HUD desktop driver starts with empty `DISPLAY` and `WAYLAND_DISPLAY`
- **THEN** it runs headless without returning an error or panicking

#### Scenario: Pipeline: ListActivity filters conversation turns and resolves channel titles
- **GIVEN** journal turns containing silent `signal` feed polls, `turn.joined` turns, a delivered proactive `signal` turn, a `telegram` text turn, and a `node` (`laptop`, title `"Ноутбук"`) voice turn
- **WHEN** `clientStatus.Activity(ctx, limit, true)` is called
- **THEN** silent `signal` and `joined` turns are excluded across pages, the `telegram` and `Ноутбук` turns retain `Channel` and `Modality`, and the proactive `signal` turn includes only Duq's delivered answer

### Requirement: Multi-target node binary distribution and signed updates
`duq` SHALL build, sign (with `program duq-node`), and serve `duq-node` binaries for `linux/amd64`, `linux/arm64`, and `windows/amd64` over `GET /node-install/{token}/duq-node?os=<os>&arch=<arch>` and `NodeUpdateService.DownloadBinary(DownloadBinaryRequest{os, arch})`, defaulting empty OS/arch to the server's platform and returning not-found for unsupported targets.

#### Scenario: Pipeline: Core serves target node binary and signature for Windows and Linux
- **GIVEN** a `link.Link` configured with multi-target binary readers and a valid node key
- **WHEN** `node.DownloadAndVerifyTarget` requests `("windows", "amd64")` and then an unsupported target `("plan9", "amd64")`
- **THEN** the Windows binary verifies against `release.Node` and the unsupported target returns `NotFound`

### Requirement: Windows PowerShell invite, scheduled task lifecycle, and tray HUD
`duq` SHALL serve a PowerShell installer at `GET /node-install/{token}/install.ps1` and include `windows_install_command` in node invites. `duq-node` SHALL accept `--env-file` (stripping UTF-8 BOM) and `--supervise`, pass `cfg.Key.Text()` to `HudServer`, replace running executables via `.old` rename, manage `\Duq\duq-node` Task Scheduler lifecycle, and render a Windows system tray icon when an interactive desktop session is active.

#### Scenario: Pipeline: Windows invite script, Task Scheduler XML, supervisor loop, and .old replacement work across platforms
- **GIVEN** an unexpired node invite, a temporary executable and `.env` file, and a stubbed command runner
- **WHEN** `WindowsScript` renders `install.ps1`, `installWindowsTask` registers `\Duq\duq-node`, `superviseLoop` restarts after a clean upgrade exit, and `ReplaceExecutable` replaces an existing binary
- **THEN** `install.ps1` targets `os=windows&arch=amd64`, the Task Scheduler XML launches `--supervise --env-file` in `InteractiveToken` mode, `superviseLoop` restarts until `ctx` is canceled, and `ReplaceExecutable` atomically swaps the binary via `.old`

### Requirement: Connected nodes upgrade automatically to the core's signed revision
When `link.WithAutoUpgrade()` is enabled and a binary source and non-empty core revision are configured, `Link` SHALL check the node's `Info.version` on tunnel acceptance and asynchronously request a signed `Upgrade` whenever `version != revision`, limiting concurrent and failing attempts per node without blocking or closing the tunnel on error.

#### Scenario: Pipeline: Outdated node upgrades automatically on tunnel acceptance
- **GIVEN** a `link.Link` configured with `WithStore`, `WithNodeTargetBinary(..., "rev-v2")`, and `WithAutoUpgrade()`, and a connected node running `node.Run` at `"rev-v1"`
- **WHEN** the node opens its tunnel and is accepted
- **THEN** `Link` triggers `Upgrade` automatically, the node downloads and verifies the signed binary for its `OS`/`Arch`, calls `ReplaceExecutable`, exits cleanly, and upon reconnecting at `"rev-v2"` stays connected with `"rev-v2"` stored

### Requirement: Android invite landing page, deep-link pairing, and APK version isolation
`duq` SHALL include `android_install_url` (`GET /node-install/{token}/android`) and `android_pair_url` (`duq://pair?origin=...&token=...`) in node invites (`nodes.InviteOffer`, `nodes_invite`, `CreateNodeInviteResponse`, and `duq node --invite --android`). `GET /node-install/{token}/android` SHALL render a dark-themed onboarding page without consuming the invite token. Nodes reporting an `android-` version prefix SHALL NOT be marked `Upgradable` or targeted by desktop binary auto-upgrade.

#### Scenario: Pipeline: Android invite page does not consume token and android-prefixed nodes skip binary auto-upgrade
- **GIVEN** an unexpired node invite and a connected node reporting version `"android-rev1"`
- **WHEN** `GET /node-install/{token}/android` is requested twice, `duq node --invite --android` runs, and `link.Link` accepts `"android-rev1"` while `Manager.List` runs
- **THEN** both `GET`s return 200 HTML with the APK download URL and `duq://pair` link, `Manager.List` reports `Upgradable: false`, and `Link` skips binary `Upgrade`

### Requirement: Multimodal text and binary media chat on paired nodes
`ClientService` SHALL serve `SendMessage` (text and binary `MessageAttachment` blobs bounded by `DUQ_MEDIA_MAX_BYTES` for authenticated paired nodes, delivering text turns without unprompted speaker TTS) and `GetTurnMedia` (raw turn media bytes), while `ListActivity` and `WatchActivity` emit `MediaRef` metadata only and `HudServer` proxies `POST /<token>/send` (`multipart/form-data`) and `GET /<token>/media` in binary Protobuf.

#### Scenario: Pipeline: Node HUD sends multimodal chat messages and serves turn media without WebSocket base64
- **GIVEN** a paired node HUD connected to `ClientService` with an active `node` channel
- **WHEN** the HUD posts a `multipart/form-data` message with text and binary image/video attachments to `/<token>/send`, receives `WatchActivity` updates, and fetches `/<token>/media`
- **THEN** `intake` records a `text`-modality `node` turn with `dialog.Blob` parts without triggering `Speech.Converse`, `WatchActivity` emits `MediaRef` metadata without raw bytes, and `/<token>/media` returns the exact binary attachment bytes and MIME type

### Requirement: The shared package pkg/node, pkg/node/local, and cmd/duq-node
`pkg/node` SHALL hold the shared node application without importing `os`, `os/exec`, `net`, `net/http`, `syscall`, or `internal/node/host`. `pkg/node/local` SHALL expose `ClientCredentials`, `NewFiles`, and `NewActions` over `internal/tunnel/tls` and `internal/node/host`. `cmd/duq-node` SHALL import only `pkg/node`, `internal/node/host`, `internal/node/voice`, `internal/nodes`, `internal/environment`, `internal/programs`, `internal/release`, `internal/tunnel/tls`, and `internal/version`.

#### Scenario: Pipeline: cmd/duq-node imports no core package outside its allowlist
- **WHEN** a file of `cmd/duq-node` imports a package of `internal` other than those named here
- **THEN** the linter refuses it

#### Scenario: Pipeline: cmd/duq-node starts no program directly
- **WHEN** a file of `cmd/duq-node` imports `os/exec` or `net`
- **THEN** the linter refuses it

#### Scenario: Pipeline: Shared node library parses invites, claims credentials, and provides scoped local files and actions
- **WHEN** `pkg/node.ParseInvite`, `pkg/node.Claim`, `pkg/node/local.ClientCredentials`, `pkg/node/local.NewFiles`, and `pkg/node/local.NewActions` run
- **THEN** valid `duq://pair` and `/node-install/{token}` links claim credentials, SPKI pins validate, `NewFiles` rejects traversal outside `root`, and `NewActions` scopes empty paths to `root`

### Requirement: On-demand voice call lifecycle when wake-word is absent
When `Voice.Wake` is `nil`, `pkg/node` SHALL keep `NodeVoiceService.Stream` open in idle without calling `Recorder.Capture`. It SHALL open `Recorder.Capture` and call `Voice.OnActive(true)` only when a call begins (`CONTROL_START_MIC`, downlink `AudioDown` audio, or `TriggerListen`), and close capture and call `Voice.OnActive(false)` on `CONTROL_STOP_MIC`, `StopListen`, stream end, or idle timeout.

#### Scenario: Pipeline: Voice node without wake-word keeps microphone closed in idle and opens capture only during active calls
- **GIVEN** a `pkg/node.Node` with `Voice.Wake == nil` connected to `link.Link`
- **WHEN** the stream opens in idle, then receives `CONTROL_START_MIC` (or `TriggerListen`), and later receives `CONTROL_STOP_MIC` (or `StopListen`) or expires its idle window
- **THEN** `Recorder.Capture` is called zero times in idle, opens once when the call activates (`OnActive(true)`), and closes immediately on hang-up (`OnActive(false)`) returning to zero-capture standby

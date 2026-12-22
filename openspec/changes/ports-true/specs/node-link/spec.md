## MODIFIED Requirements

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

### Requirement: node-link is built of these packages

The capability SHALL be built of: `internal/nodes`, the port; `internal/nodes/link`, its adapter, the core's side of
the tunnels; `internal/nodes/nodestest`, the contract and the nodes in memory; `internal/tunnel`, the metadata of a
tunnel; `internal/node`, the node's application; `internal/node/host`, the node's side of the machine;
`cmd/duq-node`, the node's composition root; and `NodeService` of `proto/duq/node/v1/node.proto`. `cmd/duq`
registers the link's service on the node listener with the link's interceptor.

#### Scenario: Pipeline: The linter holds the imports of the packages of node-link
- **WHEN** the linter runs over the repository
- **THEN** each package named here has one strict rule of its own that allows exactly the imports its requirement
  below names, and the run is green

### Requirement: The packages internal/nodes and internal/nodes/link

`internal/nodes` SHALL import the standard library only and hold the port, its errors, `KeyDigits` and the values
`Name` and `Key`. `internal/nodes/link` SHALL import the standard library, `internal/nodes`, `internal/secrets`,
`internal/tunnel`, `internal/gen`, gRPC and `github.com/jhump/grpctunnel`; it takes `secrets.Store`, declares no
interface and keeps no registry of tunnels beside the library's. Only `cmd/duq` and the tests of `internal/node`
SHALL import it. `internal/nodes/nodestest` SHALL be imported by test files only.

#### Scenario: Pipeline: The link is imported by the core's composition root alone
- **WHEN** a file outside `cmd/duq`, a test of `internal/api` among them, imports `internal/nodes/link`, or a file
  that is not a test imports `internal/nodes/nodestest`
- **THEN** the linter refuses it

### Requirement: The packages internal/node and cmd/duq-node

`internal/node` SHALL hold the node's answers and the loop of its tunnel; it SHALL import the standard library
without `os`, `os/exec`, `net` and `syscall`, `internal/gen`, `internal/nodes`, `internal/tunnel`, gRPC, `grpctunnel`
and `github.com/cenkalti/backoff/v5`. `cmd/duq-node`, its one importer, SHALL hold `main.go` and `node.go`: the
configuration, the connection and the wiring. It imports `internal/node`, `internal/node/host`, `internal/nodes`,
`internal/environment`, `internal/programs` and `internal/version`.

#### Scenario: Pipeline: The node's composition root imports nothing of the core
- **WHEN** a file of `cmd/duq-node` imports a package of `internal` other than the six named here
- **THEN** the linter refuses it

#### Scenario: Pipeline: The node's composition root starts no program
- **WHEN** a file of `cmd/duq-node` imports `os/exec` or `net`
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
  for a name with a node and for a name without one

### Requirement: The ports Installation and Readiness of the node

`internal/node` SHALL declare `Installation` (`Switch(ctx context.Context, engine string) error`) and `Readiness`
(`Ready(ctx context.Context) error`); `internal/node/host` implements both. A failed `Ready` SHALL end the node with
`readiness notification: <error>`. `node.NewService` takes the node's `nodes.Name`, and `node.Run` its `nodes.Key`;
`Run` serves the tunnels and returns `ErrRefused` for a refused key.

#### Scenario: Pipeline: A node whose readiness fails ends with its error
- **GIVEN** the node's application with a readiness that fails with `no socket`
- **WHEN** the core accepts the node's tunnel
- **THEN** `Run` returns an error whose text is `readiness notification: no socket`, and opens no second tunnel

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

## ADDED Requirements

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

### Requirement: The package internal/node/host is the node's side of the machine

`internal/node/host` SHALL hold what the node does outside its process: `Installation`, whose `Switch` runs
`duq switch <engine>` beside the node's own program; `Readiness`, the socket of `NOTIFY_SOCKET`, whose `Ready` sends
`READY=1`, nothing for an empty socket; and `InstallUnit`, the installer of the unit. It SHALL import the standard
library and `internal/atomicfile`, and only `cmd/duq-node` SHALL import it.

#### Scenario: Pipeline: The node's application cannot import its side of the machine
- **WHEN** a file of `internal/node`, or a file outside `cmd/duq-node`, imports `internal/node/host`
- **THEN** the linter refuses it

#### Scenario: The unit of the node is installed and started as before the move
- **GIVEN** the production server
- **WHEN** the install command of `README.md` is run again
- **THEN** `systemctl is-active duq-node` prints `active`, the unit file names the node's program and the `.env` of
  the install directory, and the journal of the unit holds a `ready` line written after the command

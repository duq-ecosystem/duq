## ADDED Requirements

### Requirement: A node switches the default channel when the core asks

Asked through the port `internal/nodes` to switch the default channel, a node SHALL run
`duq switch-channel <channel>` of the directory its own program lies in, in the context of its own run, and SHALL
answer with nothing when it exits with 0, otherwise with what it wrote to its standard error. The node SHALL log
`channel switch request` when it is asked, and `channel switched`, or `channel not switched` with `error`, when the
switch returns, each with `request_id` and `channel`.

#### Scenario: Pipeline: A channel switch request is answered by the connected node
- **GIVEN** the link and the node's application `alpha`, joined in one process, whose channel switch succeeds
- **WHEN** the channel switch of `alpha` to `two` is asked with the request identifier `0123`
- **THEN** the request returns no error, and the node's channel switch was called with `two`
- **AND** the node logs JSON lines with `msg` equal to `channel switch request` and then `channel switched`, each
  with `request_id` equal to `0123` and `channel` equal to `two`

#### Scenario: Pipeline: A channel switch that fails on the node returns its text and is logged
- **GIVEN** the link and the node's application `alpha`, joined in one process, whose channel switch fails with
  `boom`
- **WHEN** the channel switch of `alpha` to `two` is asked with the request identifier `0123`
- **THEN** the request fails with the node's error `boom`
- **AND** the node logs a JSON line with `msg` equal to `channel not switched`, `request_id` equal to `0123`,
  `channel` equal to `two` and `error` equal to `boom`

#### Scenario: Pipeline: A channel switch goes on when its tunnel ends
- **GIVEN** the node's application `alpha` joined in one process to a core, and a channel switch that waits
- **WHEN** the channel switch of `alpha` to `two` is asked, and the core ends
- **THEN** the request fails, and the context of the channel switch has not ended

### Requirement: The node's application is given three functions of the machine

`node.Run` SHALL take `node.Node`: the node's `nodes.Name`, the revision, the log and three functions of
`internal/node/host`, the switch of the engine, the switch of the default channel and the readiness, with no
interface for them. `Run` SHALL build the service itself, with its context and its stop; `internal/node` exports
neither the service nor its constructor. A failed readiness SHALL end the node with
`readiness notification: <error>`; a refused key is `ErrRefused`.

#### Scenario: Pipeline: A node whose readiness fails ends with its error
- **GIVEN** the node's application with a readiness that fails with `no socket`
- **WHEN** the core accepts the node's tunnel
- **THEN** `Run` returns an error whose text is `readiness notification: no socket`, and opens no second tunnel

## MODIFIED Requirements

### Requirement: The port Nodes

`internal/nodes` SHALL declare `Nodes`: `Version`, the version the node of a name runs; `SwitchEngine`, the switch
of the engine of its installation; and `SwitchChannel`, the switch of its default channel. Each takes the context,
the node's `Name` and a request identifier, which the node only logs. Each SHALL return `ErrNotConnected` for a name
with no connected node, a `*RemoteError` for a node that answered with an error or went away, and the context's
error for an ended context.

#### Scenario: Pipeline: The link and the nodes in memory keep one contract
- **WHEN** `nodestest.Contract` runs on the link, with nodes joined to it in the test's process, and on the nodes in
  memory
- **THEN** on both: a name without a node is `ErrNotConnected` for each method; a connected node answers its
  version, switches the engine and switches the default channel; a node that fails with `boom` is a `*RemoteError`
  of that text for each method; a node taken away is `ErrNotConnected`; a request waiting when its node is taken
  away is a `*RemoteError` of the cause `node disconnected`, whose text is that cause alone; and a context ended
  before the call is the context's error, for a name with a node and for a name without one, as is a context that
  ends while its request waits

### Requirement: The service NodeService

What crosses the tunnel SHALL be the gRPC service `duq.node.v1.NodeService`, served by the node and called by the
core; the tunnel's own messages are the library's, `grpctunnel.v1`. A failure of a call SHALL be its gRPC status:
the status `Unknown` with the text of the node's error. `request_id` SHALL be logged by the node and carry no
meaning on the wire. Its calls are `Accepted`, `Info` (the node's name and version), `SwitchEngine` (an engine's
name) and `SwitchChannel` (a channel's name).

#### Scenario: Pipeline: A change that breaks a message of the node's service fails the pipeline
- **WHEN** a field of `InfoResponse` is renumbered in `node.proto`
- **THEN** `buf breaking` against `master` fails

## REMOVED Requirements

### Requirement: The node's application is given two functions of the machine
**Reason**: the node is given a third function of the machine, the switch of the default channel, so the
requirement's name and its count no longer hold.
**Migration**: `The node's application is given three functions of the machine` holds its text, as
`switch-owned-by-node` left it, with the third function, and its scenario.

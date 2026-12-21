## Why

The core asks a node over a stream the node opens. To carry two requests over it, both ends write by hand what gRPC
is: every call and its result is a pair of frames with a request identifier, the core keeps a table of waiting
requests, and each end dispatches frames by their kind. A maintained library, `github.com/jhump/grpctunnel`, runs
ordinary gRPC services over a stream the other side opened; the owner allowed the dependency. Besides, the whole node
program, its loop and its answers, is written in its composition root, with no application package.

## What Changes

- What the core asks of a node is an ordinary gRPC service, `NodeService` of `proto/duq/node/v1`, with the RPCs
  `Accepted`, `Info` and `SwitchEngine`. The node serves it over a reverse tunnel of `grpctunnel` that it opens to
  the core; the core calls it as a client. The frames of `LinkService`, their request identifiers in pairs, the
  table of waiting requests and both dispatches are gone.
- The node's application is the package `internal/node`: the service the core calls, and the loop that opens the
  tunnel again after gRPC's default backoff. `cmd/duq-node` keeps the configuration, the connection, and what the
  node does outside its process (the switch by `duq switch`, the readiness datagram, the installer of its unit),
  given to the application through two interfaces it declares.
- What the owner observes is unchanged: the node connects with its key, a second stream of a name ends the first,
  the node comes back by itself, `/engine` switches the engine.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `node-link`: the core's requests to a node are RPCs of one service over a tunnel the node opens.
- `architecture`: the node has an application package.

## Impact

Code: `proto/duq/node/v1`, `proto/buf.yaml` (the retired messages), `internal/gen`, `internal/nodes/link`, the new
`internal/node`, `cmd/duq-node`, `cmd/duq/core.go` (the registration of the tunnel's service and its interceptor),
`.golangci.yaml`, `AGENTS.md`, `docs/architecture.md`, `go.mod`. Dependencies: `github.com/jhump/grpctunnel`, new,
with `github.com/fullstorydev/grpchan` it requires. The messages of the tunnel itself are the library's
(`grpctunnel.v1`), not declared in `proto/`: `A-16` gains that exception. Stored: nothing. A node of the earlier
version cannot connect to a core of this one and the reverse; both are deployed together, as the pipeline does.
Absent on purpose: a second tunnel per node, a forward tunnel, flow-control settings other than the library's
defaults.

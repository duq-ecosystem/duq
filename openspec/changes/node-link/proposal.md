## Why

The node reaches the core by connecting to NATS, whose port is published on `127.0.0.1` for it. A node on another
device cannot use that port, and opening a message broker to devices would need accounts, subject permissions and TLS
on the broker. The project owner decided that a node connects to the gateway, not to the bus: it opens the connection
itself and proves who it is with its own key, and the core reaches a node only through the gateway. This is how the
systems that connect remote agents work (GitLab Runner, Buildkite, Teleport, kubelet: the agent dials out and
authenticates with a credential of its own) and how OpenClaw and ZeroClaw connect a device to their gateway.

## What Changes

- The node opens one gRPC stream to the gateway (`duq.node.v1.LinkService.Connect`) and keeps it. It sends its name and its
  key with the call. The gateway sends it the requests of the core and takes its replies on that stream.
- The gateway listens for nodes on a port of its own, published on `127.0.0.1` only.
- For each connected node the gateway answers `duq.node.<name>.info` on the bus by asking the node. `GET
  /nodes/{name}` of the core is unchanged, with every status it has.
- The node's key: 32 random bytes that the installer generates into `.env` as `DUQ_NODE_KEY`. The gateway keeps its
  SHA-256 in the store of secrets under `node/<name>`, written by `duq-gateway node`.
- **BREAKING** The NATS port is no longer published on the host. `DUQ_NATS_PORT` and `DUQ_NODE_NATS_URL` leave
  `.env.example`; `DUQ_GATEWAY_NODE_PORT`, `DUQ_NODE_GATEWAY_ADDR` and `DUQ_NODE_KEY` enter it.
- The node no longer links the bus.
- The version is raised with `gateway`; no second raise.

## What is stored

- The store of secrets gains the row `node/<name>`: the SHA-256 of the node's key, as 64 hexadecimal digits. It
  exists so that the gateway can check a node's key after a restart without keeping the key itself.
- `.env` gains `DUQ_NODE_KEY`, the key the node on the server presents. The node is a service of the host and reads
  its configuration from that file.
- Nothing about a connection is stored: which nodes are connected is known to the running gateway only, as it was
  known to the bus only.

## What is deliberately absent

- No TLS and no listener on an address other than `127.0.0.1`. The interface of a node is complete in this change:
  a node on another device (the capability `nodes`) connects by the same service `LinkService.Connect`, with the same
  messages and the same key; that capability adds only TLS and an address reachable from outside.
- No pairing dialogue, no registration token and no list of nodes: the installer sets up the one node of the server.
- No time limit, heartbeat or retry of its own: the node reconnects by gRPC's own reconnection, and a request to a
  node waits as a bus request to it waited.
- No new request to a node: the stream carries the information request that exists.
- No queue of requests for a node that is not connected: the lookup of an absent node is 404 as before.

## Capabilities

### New Capabilities

- `node-link`: a node connects to the gateway with its key; the bus is not reachable from the host.

### Modified Capabilities

- `foundation`: the stack's published ports; the node's configuration, readiness and information requests; the
  processes that stay up.
- `install`: the installer generates the node's key and gives it to the gateway.

## Impact

- New: `proto/duq/node/v1/link.proto`, `internal/gateway/nodes` (the link service and the bus responders).
- Changed: `cmd/duq-node` (the stream in place of the bus), `cmd/duq-gateway` (the node listener, the command
  `node`), `internal/install`, `deploy/compose.yaml`, `deploy/.env.example`, `.golangci.yaml`,
  `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, the bug report template if it names a port.
- Dependency: `google.golang.org/grpc`, named by `engine-isolation`.

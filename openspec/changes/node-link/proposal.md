## Why

The node reaches the core by connecting to NATS, whose port is published on `127.0.0.1` for it. A node on another
device cannot use that port, and opening a message broker to devices would need accounts, subject permissions and TLS
on the broker. The project owner decided that a node connects to Duq itself: it opens the connection, proves who it
is with its own key, and the core, the one process that is Duq, serves it. This is how the systems that connect
remote agents work (GitLab Runner, Buildkite, Teleport, kubelet: the agent dials out and authenticates with a
credential of its own).

## What Changes

- The node opens one gRPC stream to the core (`duq.node.v1.LinkService.Connect`) and keeps it. It sends its name and
  its key with the call. The core sends it requests and takes its replies on that stream.
- The core listens for nodes on a port of its own, published on `127.0.0.1` only.
- The core reaches a node through the new port `internal/nodes`, the one interface of every node, on the server or
  on another device. `GET /nodes/{name}` asks it; the bus carries nothing of a node any more.
- The node's key: 32 random bytes that the installer generates into `.env` as `DUQ_NODE_KEY`. The core keeps its
  SHA-256 in the store of secrets under `node/<name>`, written by `duq node --name <name>`.
- **BREAKING** The NATS port is no longer published on the host. `DUQ_NATS_PORT` and `DUQ_NODE_NATS_URL` leave
  `.env.example`; `DUQ_NODES_PORT`, `DUQ_NODE_CORE_ADDR` and `DUQ_NODE_KEY` enter it.
- The node no longer links the bus. The request and reply helpers of `internal/bus`, which only the lookup used,
  are removed; the bus carries the inbox only.
- The version is raised to `0.0.0.1`, as a fix of defects of `0.0.0.0`, once for the four changes `secrets`,
  `engine-isolation`, `node-link` and `input-types`, by `input-types`.

## What is stored

- The store of secrets gains the row `node/<name>`: the SHA-256 of the node's key, as 64 hexadecimal digits. It
  exists so that the core can check a node's key after a restart without keeping the key itself.
- `.env` gains `DUQ_NODE_KEY`, the key the node on the server presents. The node is a service of the host and reads
  its configuration from that file.
- Nothing about a connection is stored: which nodes are connected is known to the running core only, as it was
  known to the bus only.

## What is deliberately absent

- No TLS and no listener on an address other than `127.0.0.1`. The interface of a node is complete in this change:
  a node on another device (the capability `nodes`) connects by the same service `LinkService.Connect`, with the same
  messages and the same key; that capability adds only TLS and an address reachable from outside.
- No pairing dialogue, no registration token and no list of nodes: the installer sets up the one node of the server.
- No time limit and no heartbeat of its own: the node reconnects by gRPC's own reconnection and, after a stream the
  core ended, with gRPC's default backoff; a request to a node has no timeout of its own, as today.
- No new request to a node: the stream carries the information request that exists.
- No queue of requests for a node that is not connected: the lookup of an absent node is 404 as before.

## Capabilities

### New Capabilities

- `node-link`: a node connects to the core with its key; the core reaches it through one port; the bus is not
  reachable from the host.

### Modified Capabilities

- `foundation`: the stack's published ports; the node's configuration, readiness and information requests; the
  processes that stay up and stop; the contract of a bus message; the lookup of a node, which moves to `node-link`.
- `install`: the installer generates the node's key and gives it to the core.

## Impact

- New: `proto/duq/node/v1/link.proto`, `internal/nodes` (the port), `internal/nodes/nodestest`, `internal/nodes/link`
  (the adapter: the link service).
- Changed: `cmd/duq-node` (the stream in place of the bus), `cmd/duq` (the node listener, the command `node`, the
  lookup on the port), `internal/bus`, `internal/install`, `deploy/compose.yaml`, `deploy/.env.example`,
  `.golangci.yaml`, `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, the bug report template if it names
  a port.
- Dependency: `google.golang.org/grpc`, named by `engine-isolation`.

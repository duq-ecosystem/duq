## Context

`cmd/duq-node/node.go` connects to NATS at `DUQ_NODE_NATS_URL`, subscribes to `duq.node.<name>.info`, answers an
`InfoRequest` with its name and build revision, writes the `ready` line and notifies systemd. The core's
`GET /nodes/{name}` sends that request on the bus and maps the bus's answers to HTTP statuses. `deploy/compose.yaml`
publishes NATS on `127.0.0.1:${DUQ_NATS_PORT}`.

## Goals / Non-Goals

**Goals:** the node speaks to the gateway only; the bus has no door on the host; the core's lookup is unchanged; the
messages are those a node on another device will use.

**Non-Goals:** access from another device, tools of a node, a registry of nodes.

## Decisions

### D-1. One stream, opened by the node

`proto/duq/node/v1/link.proto` declares `service LinkService { rpc Connect(stream ConnectRequest) returns (stream ConnectResponse); }`.
The call carries the metadata `duq-node-name` and `authorization: Bearer <key>`. `ConnectResponse` is one of `welcome`
(empty; the first frame of an accepted stream) or `info` (`request_id`, `duq.node.v1.InfoRequest`). `ConnectRequest` is
`info_result` (`request_id`, and one of `duq.node.v1.InfoResponse` or `error`, a text). The connection uses
`grpc.WithTransportCredentials(insecure.NewCredentials())`: the listener is on the loopback address.

Rejected: a NATS leaf node or a NATS user for each node (accounts, permissions and TLS on the broker, and a broker
port given to devices, which no surveyed control plane does). Rejected: a WebSocket protocol of our own.

### D-2. The gateway's side

The gateway reads `DUQ_GATEWAY_NODE_ADDR` (compose: `:9092`) and serves `LinkService` there, on a listener apart from the
one of `engine-isolation`. Compose publishes it as `127.0.0.1:${DUQ_GATEWAY_NODE_PORT}:9092` and no longer publishes
NATS.

`internal/gateway/nodes` accepts a stream when the name matches the node name pattern of `foundation` and the
SHA-256 of the key equals, by `crypto/subtle.ConstantTimeCompare`, the value of `node/<name>` in the store;
otherwise it ends the call with the gRPC status `Unauthenticated` (also when the store has no such row). An accepted
stream replaces an older stream of the same name, which is ended. It then subscribes to `duq.node.<name>.info`
(`bus.Respond`), sends `welcome`, and for each bus request sends `info` with the request's `Duq-Request-Id` and
answers the bus with the node's result: the `InfoResponse`, or `Duq-Error` with the node's error text. When the
stream ends it removes the subscription and answers the requests still waiting with `Duq-Error: node disconnected`.
With no stream of a name there is no subscription, so the core's lookup gets the bus's "no responders" and returns
404 as today.

### D-3. The node's side

The node reads `DUQ_NODE_NAME`, `DUQ_NODE_GATEWAY_ADDR` and `DUQ_NODE_KEY` (64 hexadecimal digits). It calls
`Connect` with `grpc.WaitForReady(true)`, so the call waits while the gateway is unreachable and gRPC reconnects by
its own backoff; no timer is added. On `welcome` it writes the `ready` line and, the first time, notifies systemd as
today. On `info` it writes the `info request` line with the `request_id` and replies. When the stream ends with
`Unauthenticated` it ends with `duq-node: the gateway refused the node's key` and the exit code 1; on any other end
it writes a JSON line with `"msg":"disconnected"` and calls `Connect` again. The node imports `internal/bus` no more.

### D-4. The key

The installer generates `DUQ_NODE_KEY` when the existing `.env` has none, by the function that generates the store
key. Before it starts the stack it runs `docker compose run --rm -T gateway node --name <DUQ_NODE_NAME>` with the key
on standard input; `duq-gateway node` reads standard input to its end, cuts one trailing line break, refuses a value
that is not 64 hexadecimal digits, and puts the SHA-256 of the key, as hexadecimal digits, into the store under
`node/<name>`. It runs at every installation; putting replaces. The service `gateway` is given no `DUQ_NODE_KEY`.

### D-5. Import rules

`.golangci.yaml`: `cmd/duq-node` imports neither `internal/bus` nor `internal/secrets`.

## Risks / Trade-offs

- [Every local process of the host can reach the node port] → it needs the key, which is in a file only root reads.
- [A node whose key the gateway refuses restarts under systemd without end] → each start writes the one error line;
  the owner runs the install command, which gives the gateway the key of `.env`.
- [The gateway restarts] → the node's stream ends and `Connect` waits; lookups return 404 until it is back.

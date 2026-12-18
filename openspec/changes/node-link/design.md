## Context

`cmd/duq-node/node.go` connects to NATS at `DUQ_NODE_NATS_URL`, subscribes to `duq.node.<name>.info`, answers an
`InfoRequest` with its name and build revision, writes the `ready` line and notifies systemd. The core's
`GET /nodes/{name}` sends that request on the bus and maps the bus's answers to HTTP statuses. `deploy/compose.yaml`
publishes NATS on `127.0.0.1:${DUQ_NATS_PORT}`.

## Goals / Non-Goals

**Goals:** the node speaks to the core only; the bus has no door on the host; one port for every node; the messages
are those a node on another device will use.

**Non-Goals:** access from another device, tools of a node, a registry of nodes.

## Decisions

### D-1. The port

`internal/nodes` declares what the core asks of a node:

```go
var ErrNotConnected = errors.New("node not connected")

// RemoteError is the error a node answered with, or the end of its stream while a request waited.
type RemoteError struct{ Cause string }

type Info struct{ Name, Version string }

type Nodes interface {
	Info(ctx context.Context, name, requestID string) (Info, error)
}
```

`internal/nodes/nodestest` holds its in-memory implementation (`test-pyramid`, D-3). The node name pattern moves from
`internal/bus` to `internal/nodes` (`NamePattern`).

### D-2. One stream, opened by the node

`proto/duq/node/v1/link.proto` declares `service LinkService { rpc Connect(stream ConnectRequest) returns (stream ConnectResponse); }`.
The call carries the metadata `duq-node-name` and `authorization: Bearer <key>`. `ConnectResponse` is one of `welcome`
(empty; the first frame of an accepted stream) or `info` (`request_id`, `duq.node.v1.InfoRequest`). `ConnectRequest` is
`info_result` (`request_id`, and one of `duq.node.v1.InfoResponse` or `error`, a text). The connection uses
`grpc.WithTransportCredentials(insecure.NewCredentials())`: the listener is on the loopback address.

Rejected: a NATS leaf node or a NATS user for each node (accounts, permissions and TLS on the broker, and a broker
port given to devices). Rejected: a WebSocket protocol of our own. Rejected: a process of its own between the node
and the core (the owner: Duq is one process).

### D-3. The core's side

`internal/nodes/link` implements `nodes.Nodes` and `LinkServiceServer`. It accepts a stream when the name matches the
node name pattern and the SHA-256 of the key's text (its 64 hexadecimal digits as sent), written as lowercase hexadecimal digits, equals, by
`crypto/subtle.ConstantTimeCompare`, the value of `node/<name>` in the store of secrets; otherwise it ends the call with the gRPC status `Unauthenticated` (also when
the store has no such row); a store that fails ends the call with that error. An accepted stream replaces an older stream of the same name, which is ended; then
`welcome` is sent. `Info` sends `info` with the request's identifier on the stream of that name and returns the
node's `InfoResponse`; it returns `ErrNotConnected` when no stream of the name exists, `RemoteError` with the node's
error text, `RemoteError{"node disconnected"}` when the stream ends while it waits, and `RemoteError{"empty reply"}`
for a result with neither a response nor an error.

The core reads `DUQ_NODES_ADDR` (compose: `:9090`) and serves `LinkService` there with `grpc.NewServer`. Compose
publishes it as `127.0.0.1:${DUQ_NODES_PORT}:9090` and no longer publishes NATS. `GET /nodes/{name}` calls `Info`
with the HTTP request's identifier: 200 with the node's name and version, 400 for an invalid name, 404
`node not found` for `ErrNotConnected`, 502 `node error: <cause>` for a `RemoteError`. Any other error of `Info` is the end
of the HTTP request itself, whose caller is gone: 500 with the error's text. The bus connection is not
checked. `bus.Request`, `bus.Respond`, `bus.RespondError`, `bus.Decode`, `bus.NodeInfoSubject`, `bus.RemoteError` and
`bus.DecodeError` have no caller left and are removed.

### D-4. The node's side

The node reads `DUQ_NODE_NAME`, `DUQ_NODE_CORE_ADDR` and `DUQ_NODE_KEY` (64 hexadecimal digits). It calls
`Connect` with `grpc.WaitForReady(true)`, so the call waits while the core is unreachable and gRPC reconnects by
its own backoff; no timer is added. On `welcome` it writes the `ready` line and, the first time, notifies systemd as
today. On `info` it writes the `info request` line with the `request_id` and replies. When the stream ends with
`Unauthenticated` it ends with `duq-node: the core refused the node's key` and the exit code 1; on any other end
it writes a JSON line with `"msg":"disconnected"` and the field `error`, and calls `Connect` again after a pause. The
pause is gRPC's connection backoff applied to the stream: it starts at `BaseDelay`, grows by `Multiplier` with
`Jitter` up to `MaxDelay` of `google.golang.org/grpc/backoff.DefaultConfig`, the one source of these numbers, and
starts over after a `welcome`. Without it a core that ends every accepted stream at once (a failing store) would
make the node spin; gRPC's own backoff covers only a lost transport. The node imports `internal/bus` no more.

### D-5. The key

The installer generates `DUQ_NODE_KEY` when the existing `.env` has none, by the function that generates the store
key. In the step `Database and bus`, after the channel's credential, it runs
`docker compose run --rm -T duq node --name <DUQ_NODE_NAME>` with the key on standard input; `duq node` applies the
migrations as `duq pair` does, reads standard input to its end, cuts one trailing line break, refuses a value that is
not 64 hexadecimal digits, and puts the SHA-256 of the key, as hexadecimal digits, into the store under
`node/<name>`. It runs at every installation; putting replaces. The service `duq` is given no `DUQ_NODE_KEY`.

### D-6. Import rules

`.golangci.yaml`: `cmd/duq-node` imports neither `internal/bus`, `nats.go` nor `internal/secrets`; of `internal/nodes`
it uses `NamePattern`, the one source of the node name pattern;
`internal/nodes/link` is imported by `cmd/duq` only; `internal/nodes/nodestest` by test files only.

## Risks / Trade-offs

- [Every local process of the host can reach the node port] → it needs the key, which is in a file only root reads.
- [A node whose key the core refuses restarts under systemd without end] → each start writes the one error line;
  the owner runs the install command, which gives the core the key of `.env`.
- [The core restarts] → the node's stream ends and `Connect` waits; the node is ready again once the core serves.

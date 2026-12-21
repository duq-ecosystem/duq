## Decisions

- **D-1 The service.** `proto/duq/node/v1/node.proto`: `service NodeService` with `Accepted(AcceptedRequest)
  returns (AcceptedResponse)`, `Info(InfoRequest) returns (InfoResponse)`, `SwitchEngine(SwitchEngineRequest)
  returns (SwitchEngineResponse)`. `InfoRequest` and `SwitchEngineRequest` carry `request_id`, logged by the node as
  now; `SwitchEngineRequest` carries `engine`. An RPC's failure is its gRPC status; the core turns a status of a
  node's handler into `nodes.RemoteError` with the status's message. `link.proto` is deleted and named under
  `FILE_NO_DELETE` of `proto/buf.yaml` with the reason.
- **D-2 The core's side.** `internal/nodes/link` builds one `grpctunnel.TunnelServiceHandler` with
  `AffinityKey` returning the node's name read from the tunnel's metadata, and `OnReverseTunnelOpen` that closes
  the channel kept for that name, keeps the new one, and calls `Accepted` on it. `Link.Info` and
  `Link.SwitchEngine` call `nodev1.NewNodeServiceClient(handler.KeyAsChannel(name))`; a key that is not ready is
  `nodes.ErrNotConnected`. `Link.Service()` returns the tunnel's service for `cmd/duq` to register, and
  `Link.Authenticate` is the stream interceptor `cmd/duq` gives the node listener's server: the present
  `authenticate`, unchanged.
- **D-3 The node's application.** `internal/node`: `Service`, the implementation of `NodeService`, built of the
  node's name, the revision, a logger and two interfaces declared there: `Installation` with
  `Switch(ctx, engine string) error`, and `Readiness` with `Ready(ctx) error`. `Run(ctx, stub, service)` opens the
  tunnel by `grpctunnel.NewReverseTunnelServer(stub)` and `Serve` with the outgoing metadata of the name and the
  key, and opens it again after the pause the node has now (the function `pause`, moved as it is, its `nolint`
  kept); the ends that stop the node (a refused key, a failed readiness) are as now.
- **D-4 The composition root.** `cmd/duq-node` keeps `config`, the connection, `runSwitch` behind `Installation`,
  `notifyReady` behind `Readiness`, the installer of the unit, `main`.
- **D-5 The rules.** depguard: `internal/node` allows the standard library without `os`, `os/exec`, `net`,
  `syscall`, and `internal/gen`, `internal/nodes`, gRPC and `grpctunnel`; `grpctunnel` is allowed there and in
  `internal/nodes/link` only. `A-2`, `A-3`, `A-16` and the rows of `AGENTS.md` follow.

The unit tests join the pair by `bufconn` as the present tests of the link do. A scenario of `node-link` that the
tunnel cannot hold as written is reported, not decided.

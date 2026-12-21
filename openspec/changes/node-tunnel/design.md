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

## From the full reading (every line, 21.12)

Findings of `full-scan-2026-12-21/result1.md`, `result8.md` and `result9.md` in the process directory that lie in
this change's files; the executor reads each and the place whole.

- **R-1** (result8 F-1, F-2, F-2a) If the tunnel's library serves the engine's reverse calls too, the hand-written
  correlation of `internal/engine/remote` goes with the link's; if it does not, `deliver` ends the stream on a
  result nobody waits for, and the presence of tools crosses the stream explicitly. The executor says which.
- **R-2** (result9 n.16, n.24, n.26) The correlation identifier is the transport's own; the port `nodes` takes no
  `requestID` for it. `SecretName` and `Hash` of a node's key lie beside `ValidKey` in the port. The comments of
  the proto name the service as it is named.
- **R-3** (result1, `cmd/duq-node`) The node's application (what it answers and does at the core's request) lies
  in `internal/node`; `cmd/duq-node` only builds and runs it; the backoff is gRPC's own, with no loop written by
  hand. The tests of `cmd/duq-node` the reading marks CUT (`TestInstallWithAnUnknownFlag`,
  `TestInstallIntoAMissingUnitDirectory`, `TestInstallWhenTheUnitCannotReplaceItsTarget`) are deleted unless one
  is the only test of a scenario of a current spec.
- **R-4** (result8 F-3 … F-6) Tests of `internal/engine/remote`: `TestWatchIsCalledInOrder` and
  `TestWatchAndToolCallsInterleavedWithoutRace` are named for and assert what they show; `TestToolPartsRoundTrip`
  is merged into the reply test; the copy of the port's error text beside `errors.Is` and the `select … default`
  check that proves nothing are deleted.

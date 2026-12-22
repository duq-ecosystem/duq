## Why

The architecture says a program builds its real network transports only in its `outside.go` and gives them as
values; `cmd/duq/outside.go` is the core's single way out. The linter holds only half of it: forbidigo refuses
`http.DefaultTransport` and `http.DefaultClient` everywhere, and listeners and dials in unit tests (`A-14`), and
nothing else in the working code. Any package can still build an `http.Transport`, a `net.Dialer` or a
`net.ListenConfig`, call `net.Dial`, `grpc.NewClient` or `http.Get`, and the linter says nothing. The owner asked to
close the hole with the linter.

An audit of `master` found four places of the working code outside an `outside.go` that open a connection or a
listener: `cmd/duq/engine.go` (the gRPC client of the engine port), `cmd/duq-node/node.go` (the gRPC client of the
core), `internal/engine/mcpbridge/bridge.go` (the loopback listener of a runtime's MCP bridge) and
`internal/node/host/readiness.go` (the dial of the service manager's socket).

## What Changes

- One forbidigo rule of `.golangci.yaml` refuses, in every Go file of the working code but a program's
  `outside.go`, the names that open a connection or a listener (`design.md`, D-1), with the message
  `a program opens a connection or a listener in its outside.go alone and gives it as a value`.
- `cmd/duq/engine.go`'s `dialEngine` moves, unchanged, into `cmd/duq/outside.go`.
- `cmd/duq-node/outside.go`, the node's way out, holds `dialCore`, the gRPC client of the core that `node.go` built.
- `mcpbridge.Loopback` no longer listens itself: it takes the listen function and returns the bridge's `Listen`.
  `adapter.Config` gains `Listen`, which `cmd/duq` sets to the listen of its `outside.go` for an adapter with a
  runtime; the adapters `claude` and `antigravity` give it to `Loopback`.
- `docs/architecture.md` (`A-3`) and `AGENTS.md` state the rule.
- The node's notification of readiness to systemd's socket stays in `internal/node/host/readiness.go`, the node's
  side of its own machine (`A-2`), and the rule excludes that one file by its path (D-5).
- The client of the MCP servers, the client of the MCP Registry and the Telegram bot refuse a nil transport with an
  error, which the core returns at start (D-6); `mcp.New` and `registry.New` return an error.

No other behaviour changes: the same dialers and listeners open the same addresses; only the file that names them
moves.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: the requirement of `cmd/duq/outside.go` names the gRPC client of the engine port; a new requirement
  says that only a program's `outside.go` opens a connection or a listener, held by the linter; another, that a
  client of a given transport refuses a nil one.

## Impact

Stored: nothing; no table. Configuration: no variable. Dependencies: none added, none removed; forbidigo is already
enabled. Code: `.golangci.yaml`, `cmd/duq/outside.go`, `cmd/duq/engine.go`, `cmd/duq/core.go`,
`cmd/duq-node/outside.go` (new), `cmd/duq-node/node.go`, `internal/engine/adapter`, `internal/engine/mcpbridge`,
`internal/engine/claude`, `internal/engine/antigravity`, `internal/connectors/mcp`, `internal/connectors/registry`,
`internal/channel/telegram`, `docs/architecture.md`, `AGENTS.md`.

Deliberately absent: no checker program of our own; no new linter; no `nolint` directive; no change of which
dialer refuses a non-public address; no change of the rule of unit tests (`A-14`), which keeps holding the tests and
their doubles. Outside the linter remain (D-3): a literal `http.Client{}` without the field `Transport` in a file
other than an `outside.go`, which no maintained linter of golangci-lint expresses; the default clients inside
libraries; the programs run by `os/exec`. `native.New` keeps no refusal of a nil transport: its signature is the
declaration `adapter.Adapter.New`, which this change does not alter (D-6).

## REMOVED Requirements

### Requirement: The packages internal/node and cmd/duq-node
**Reason**: Replaced by the shared exported library `pkg/node` and local helper package `pkg/node/local` so desktop and mobile nodes share one implementation.

### Requirement: Exported mobile node bridge package
**Reason**: Merged into `pkg/node` and `pkg/node/local` so mobile and desktop nodes import the exact same library without a separate `pkg/nodemobile` wrapper.

## ADDED Requirements

### Requirement: The shared package pkg/node, pkg/node/local, and cmd/duq-node
`pkg/node` SHALL hold the shared node application without importing `os`, `os/exec`, `net`, `net/http`, `syscall`, or `internal/node/host`. `pkg/node/local` SHALL expose `ClientCredentials`, `NewFiles`, and `NewActions` over `internal/tunnel/tls` and `internal/node/host`. `cmd/duq-node` SHALL import only `pkg/node`, `internal/node/host`, `internal/node/voice`, `internal/nodes`, `internal/environment`, `internal/programs`, `internal/release`, `internal/tunnel/tls`, and `internal/version`.

#### Scenario: Pipeline: cmd/duq-node imports no core package outside its allowlist
- **WHEN** a file of `cmd/duq-node` imports a package of `internal` other than those named here
- **THEN** the linter refuses it

#### Scenario: Pipeline: cmd/duq-node starts no program directly
- **WHEN** a file of `cmd/duq-node` imports `os/exec` or `net`
- **THEN** the linter refuses it

#### Scenario: Pipeline: Shared node library parses invites, claims credentials, and provides scoped local files and actions
- **WHEN** `pkg/node.ParseInvite`, `pkg/node.Claim`, `pkg/node/local.ClientCredentials`, `pkg/node/local.NewFiles`, and `pkg/node/local.NewActions` run
- **THEN** valid `duq://pair` and `/node-install/{token}` links claim credentials, SPKI pins validate, `NewFiles` rejects traversal outside `root`, and `NewActions` scopes empty paths to `root`

### Requirement: On-demand voice call lifecycle when wake-word is absent
When `Voice.Wake` is `nil`, `pkg/node` SHALL keep `NodeVoiceService.Stream` open in idle without calling `Recorder.Capture`. It SHALL open `Recorder.Capture` and call `Voice.OnActive(true)` only when a call begins (`CONTROL_START_MIC`, downlink `AudioDown` audio, or `TriggerListen`), and close capture and call `Voice.OnActive(false)` on `CONTROL_STOP_MIC`, `StopListen`, stream end, or idle timeout.

#### Scenario: Pipeline: Voice node without wake-word keeps microphone closed in idle and opens capture only during active calls
- **GIVEN** a `pkg/node.Node` with `Voice.Wake == nil` connected to `link.Link`
- **WHEN** the stream opens in idle, then receives `CONTROL_START_MIC` (or `TriggerListen`), and later receives `CONTROL_STOP_MIC` (or `StopListen`) or expires its idle window
- **THEN** `Recorder.Capture` is called zero times in idle, opens once when the call activates (`OnActive(true)`), and closes immediately on hang-up (`OnActive(false)`) returning to zero-capture standby

## MODIFIED Requirements

### Requirement: node-link is built of these packages

The capability SHALL be built of `internal/nodes`, the port; `internal/nodes/link`, its adapter;
`internal/nodes/nodestest`, the contract and the nodes in memory; `internal/tunnel`; `pkg/node`, the shared node
library; `pkg/node/local`, its local host/TLS helpers; `internal/node/host`, its side of the machine; `cmd/duq-node`;
and `NodeService` of `proto/duq/node/v1/node.proto`. `cmd/duq` SHALL register the link's service on the node listener
with the link's interceptor.

#### Scenario: Pipeline: The linter holds the imports of the packages of node-link
- **WHEN** the linter runs over the repository
- **THEN** each package named here has one strict rule of its own that allows exactly the imports its requirement
  below names, and the run is green

### Requirement: The packages internal/nodes and internal/nodes/link

`internal/nodes` SHALL import the standard library only and hold the port, its errors, `KeyDigits`, `Name` and
`Key`. `internal/nodes/link` SHALL import the standard library, `internal/nodes`, `internal/secrets`,
`internal/tunnel`, `internal/gen`, gRPC and `grpctunnel`, take `secrets.Store`, declare no interface and keep no
registry of tunnels; only `cmd/duq` and the tests of `pkg/node` SHALL import it, and only test files
`internal/nodes/nodestest`.

#### Scenario: Pipeline: The link is imported by the core's composition root alone
- **WHEN** a file outside `cmd/duq`, a test of `internal/api` among them, imports `internal/nodes/link`, or a file
  that is not a test imports `internal/nodes/nodestest`
- **THEN** the linter refuses it

### Requirement: The node's application is given two functions of the machine
`node.Run` SHALL take `node.Node`, the node's `node.Name`, the revision, the log and two functions `cmd/duq-node`
gives of `internal/node/host`, the switch of the engine and the readiness, for which `pkg/node` SHALL declare no
interface; and the `node.Key`, returning `ErrRefused` for a refused one. `Run` SHALL build the service itself, with
its context and the stop of it; the service SHALL not be exported. A failed readiness SHALL end the node with
`readiness notification: <error>`.

#### Scenario: Pipeline: A node whose readiness fails ends with its error
- **GIVEN** the node's application with a readiness that fails with `no socket`
- **WHEN** the core accepts the node's tunnel
- **THEN** `Run` returns an error whose text is `readiness notification: no socket`, and opens no second tunnel

### Requirement: internal/node/host is the node's side of the machine
`internal/node/host` SHALL hold the node's host operations (`Installation`, `Readiness`, `InstallUnit`, `HudServer`, `LocalFiles`, `LocalActions`). `cmd/duq-node` and `pkg/node/local` SHALL be its only importers; `pkg/node` SHALL NOT import it. Of this module it SHALL import only `internal/atomicfile` and `internal/programs`.

#### Scenario: Pipeline: The node's application cannot import its side of the machine
- **WHEN** a file of `pkg/node`, or a file outside `cmd/duq-node` and `pkg/node/local`, imports `internal/node/host`
- **THEN** the linter refuses it

#### Scenario: The unit of the node is installed and started as before the move
- **GIVEN** the production server
- **WHEN** the install command of `README.md` is run again
- **THEN** `systemctl is-active duq-node` prints `active`, the unit file names the node's program and the `.env` of
  the install directory, and the journal of the unit holds a `ready` line written after the command

# nest Specification

## Purpose

`duq nest` is Duq's server-side host daemon ("hands" on the machine Duq is deployed on). It connects to the core over loopback gRPC (`DUQ_NEST_ADDR`) with `DUQ_NEST_KEY` and executes host-level operations such as switching the Compose engine (`duq switch`), cleanly separated from paired client device nodes (`duq-node`).

## Requirements

### Requirement: The nest service acts for Duq on its own server

`internal/nest` SHALL define the `nest.Nest` port (`Version`, `SwitchEngine`) and `nest.Key`. `internal/nest/link` SHALL serve a loopback gRPC reverse tunnel authenticated with `secrets.Nest()`. `internal/nest/daemon` SHALL connect to `DUQ_NEST_ADDR` with `DUQ_NEST_KEY`, serve `NestService`, and run switches in its run context. `internal/nest/host` SHALL hold host execution (`Installation.Switch`, `Readiness`, `InstallUnit` for `duq-nest.service`).

#### Scenario: Pipeline: Nest daemon connects, answers info, and switches engine when tunnel closes
- **GIVEN** `nestlink.Link` backed by `secrets.Nest()` and `nestdaemon.Run` in one process
- **WHEN** `Version` and `SwitchEngine` are called
- **THEN** `Version` returns the daemon's revision and `SwitchEngine` completes even if the core closes the tunnel mid-switch

### Requirement: The installer sets up duq-nest.service and retires the legacy server node

`duq install` SHALL generate `DUQ_NEST_KEY`, derive `DUQ_NEST_ADDR` from `DUQ_NEST_PORT`, keep `secrets.Nest()` via `duq nest --key --tls-pin` (cleaning up any legacy `node/server` secret and `nodes` row), and install `/etc/systemd/system/duq-nest.service` (`duq nest`) while disabling/removing any legacy server `duq-node.service` and `duq-node` binary.

#### Scenario: Nest key command stores nest secret and retires legacy server node
- **GIVEN** a secrets store holding a legacy `node/server` entry
- **WHEN** `duq nest --key --tls-pin` runs with a valid 64-hex key
- **THEN** `secrets.Nest()` holds the SHA-256 hash, `node/server` is deleted, and a valid 44-char TLS SPKI pin is printed

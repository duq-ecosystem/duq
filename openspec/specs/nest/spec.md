# nest Specification

## Purpose

`duq nest` is Duq's server-side host daemon ("hands" on the machine Duq is deployed on). It connects to the core over loopback gRPC (`DUQ_NEST_ADDR`) with `DUQ_NEST_KEY` and executes host-level operations such as switching the Compose engine (`duq switch`), cleanly separated from paired client device nodes (`duq-node`).

## Requirements

### Requirement: The nest service acts for Duq on its own server

`internal/nest` SHALL define `nest.Nest` (`Version`, `SwitchEngine`, `ExecCommand`) and `nest.Key`. `internal/nest/link` SHALL serve a loopback gRPC tunnel authenticated with `secrets.Nest()`. `internal/nest/daemon` SHALL keep `SwitchEngine` and `ExecCommand` alive across tunnel drops while canceling `ExecCommand` on open-tunnel caller cancel or daemon stop. `internal/nest/host` SHALL hold `Installation`, `CleanEnviron`, `Readiness`, and `InstallUnit`.

#### Scenario: Pipeline: Nest daemon connects, answers info, and switches engine when tunnel closes
- **GIVEN** `nestlink.Link` backed by `secrets.Nest()` and `nestdaemon.Run` in one process
- **WHEN** `Version` and `SwitchEngine` are called
- **THEN** `Version` returns the daemon's revision and `SwitchEngine` completes even if the core closes the tunnel mid-switch

#### Scenario: Pipeline: Nest daemon executes command over reverse tunnel
- **GIVEN** `nestlink.Link` and `nestdaemon.Run` connected in one process
- **WHEN** `ExecCommand` is called over the tunnel, when the tunnel drops mid-command, and when the caller cancels `ExecCommand` while the tunnel stays open
- **THEN** `ExecCommand` forwards all fields including `Background`, continues running under the daemon context when the tunnel drops, and cancels the execution context when the caller cancels on an open tunnel

#### Scenario: Pipeline: Nest host executes bash command with timeout, bounded output, and process-group cleanup
- **WHEN** `Installation.ExecWithEnv` runs synchronous and `Background` commands with `DUQ_*` and `COMPOSE_*` variables in its input environment, output exceeding `64 KiB`, and commands exceeding timeout
- **THEN** it strips `DUQ_*` and `COMPOSE_*` variables while setting non-interactive defaults, returns immediately with a detached PID when `Background` is true, preserves both head and tail with a byte-count marker within `64 KiB` on overflow, and kills the synchronous process group on timeout

### Requirement: The installer sets up duq-nest.service and retires the legacy server node

`duq install` SHALL generate `DUQ_NEST_KEY`, derive `DUQ_NEST_ADDR` from `DUQ_NEST_PORT`, keep `secrets.Nest()` via `duq nest --key --tls-pin` (cleaning up any legacy `node/server` secret and `nodes` row), and install `/etc/systemd/system/duq-nest.service` (`duq nest`) while disabling/removing any legacy server `duq-node.service` and `duq-node` binary.

#### Scenario: Nest key command stores nest secret and retires legacy server node
- **GIVEN** a secrets store holding a legacy `node/server` entry
- **WHEN** `duq nest --key --tls-pin` runs with a valid 64-hex key
- **THEN** `secrets.Nest()` holds the SHA-256 hash, `node/server` is deleted, and a valid 44-char TLS SPKI pin is printed

### Requirement: Built-in server bash tool over nest

`internal/nest/tools` SHALL provide the built-in `bash` tool (`Consequences: false`, no approval card), wired into `cmd/duq`, executing host shell commands (including `workdir`, `timeout_seconds`, and `background` detachment) via `nest.Nest.ExecCommand` and returning exit code, stdout, stderr, and truncation markers (or `IsError: true` when disconnected or invalid).

#### Scenario: Pipeline: Built-in bash tool runs on connected nest without approval and reports disconnected nest
- **GIVEN** `nesttools.Bash` wrapped by `approval.Gate` over a `nest.Nest`
- **WHEN** `bash` is called with `background` while `nest` is connected and while `nest` is disconnected
- **THEN** `bash` has `Consequences: false`, forwards `Background` through the gate without recording a pending approval when connected, and returns an `IsError: true` result when disconnected or given invalid arguments

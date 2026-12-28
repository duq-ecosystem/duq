# nest Specification

## Purpose

`duq nest` is Duq's server-side host daemon ("hands" on the machine Duq is deployed on). It connects to the core over loopback gRPC (`DUQ_NEST_ADDR`) with `DUQ_NEST_KEY` and executes host-level operations such as switching the Compose engine (`duq switch`), cleanly separated from paired client device nodes (`duq-node`).

## Requirements

### Requirement: The nest service acts for Duq on its own server

`internal/nest` SHALL define the `nest.Nest` port (`Version`, `SwitchEngine`, `ExecCommand`) and `nest.Key`. `internal/nest/link` SHALL serve a loopback gRPC reverse tunnel authenticated with `secrets.Nest()`. `internal/nest/daemon` SHALL serve `NestService` over `DUQ_NEST_ADDR` with `DUQ_NEST_KEY`, running switches in its run context and `ExecCommand` in the call context. `internal/nest/host` SHALL hold `Installation.Switch`, `Installation.Exec`, `Readiness`, and `InstallUnit`.

#### Scenario: Pipeline: Nest daemon connects, answers info, and switches engine when tunnel closes
- **GIVEN** `nestlink.Link` backed by `secrets.Nest()` and `nestdaemon.Run` in one process
- **WHEN** `Version` and `SwitchEngine` are called
- **THEN** `Version` returns the daemon's revision and `SwitchEngine` completes even if the core closes the tunnel mid-switch

#### Scenario: Pipeline: Nest daemon executes command over reverse tunnel
- **GIVEN** `nestlink.Link` and `nestdaemon.Run` connected in one process
- **WHEN** `ExecCommand` is called over the tunnel
- **THEN** the daemon invokes `Config.ExecCommand` with the request parameters and returns exit code, stdout, stderr, and truncation flag

#### Scenario: Pipeline: Nest host executes bash command with timeout, bounded output, and process-group cleanup
- **WHEN** `Installation.Exec` runs a shell command (`bash -c` or `sh -c`) that succeeds, exits non-zero, exceeds `64 KiB`, or exceeds its timeout
- **THEN** it defaults an empty `workdir` to the installation directory, caps stdout/stderr at `64 KiB` (`Truncated` true when capped), and kills the spawned process group returning `context.DeadlineExceeded` on timeout (`60s` default, `600s` max)

### Requirement: The installer sets up duq-nest.service and retires the legacy server node

`duq install` SHALL generate `DUQ_NEST_KEY`, derive `DUQ_NEST_ADDR` from `DUQ_NEST_PORT`, keep `secrets.Nest()` via `duq nest --key --tls-pin` (cleaning up any legacy `node/server` secret and `nodes` row), and install `/etc/systemd/system/duq-nest.service` (`duq nest`) while disabling/removing any legacy server `duq-node.service` and `duq-node` binary.

#### Scenario: Nest key command stores nest secret and retires legacy server node
- **GIVEN** a secrets store holding a legacy `node/server` entry
- **WHEN** `duq nest --key --tls-pin` runs with a valid 64-hex key
- **THEN** `secrets.Nest()` holds the SHA-256 hash, `node/server` is deleted, and a valid 44-char TLS SPKI pin is printed

### Requirement: Built-in server bash tool over nest

`internal/nest/tools` SHALL provide the built-in `bash` tool (`Consequences: false`, no approval card), wired into `cmd/duq`'s top-level core tools, executing shell commands on the server host through `nest.Nest.ExecCommand` and returning formatted exit code, stdout, stderr, and truncation markers (or an `IsError: true` result when arguments are invalid or `duq nest` is disconnected).

#### Scenario: Pipeline: Built-in bash tool runs on connected nest without approval and reports disconnected nest
- **GIVEN** `nesttools.Bash` wrapped by `approval.Gate` over a `nest.Nest`
- **WHEN** `bash` is called while `nest` is connected and while `nest` is disconnected
- **THEN** `bash` has `Consequences: false`, executes directly through the gate without recording a pending approval when connected, and returns an `IsError: true` result when disconnected or given invalid arguments

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Built-in server bash tool over nest

`internal/nest/tools` SHALL provide the built-in `bash` tool (`Consequences: false`, no approval card), wired into `cmd/duq`'s top-level core tools, executing shell commands on the server host through `nest.Nest.ExecCommand` and returning formatted exit code, stdout, stderr, and truncation markers (or an `IsError: true` result when arguments are invalid or `duq nest` is disconnected).

#### Scenario: Pipeline: Built-in bash tool runs on connected nest without approval and reports disconnected nest
- **GIVEN** `nesttools.Bash` wrapped by `approval.Gate` over a `nest.Nest`
- **WHEN** `bash` is called while `nest` is connected and while `nest` is disconnected
- **THEN** `bash` has `Consequences: false`, executes directly through the gate without recording a pending approval when connected, and returns an `IsError: true` result when disconnected or given invalid arguments

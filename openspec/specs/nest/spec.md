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

### Requirement: Server browser operations over nest
`internal/nest` SHALL define the 3-method `nest.Browser` interface (`BrowserTabs`, `BrowserSnapshot`, `BrowserAct`, `A-4`), served over `duq.nest.v1.NestService` by `internal/nest/daemon` and `internal/nest/host` using `github.com/duq-ecosystem/cua/browser` against the server host's headless browser with a persistent profile directory.

#### Scenario: Pipeline: Nest link and daemon serve BrowserTabs, BrowserSnapshot, and BrowserAct
- **GIVEN** `nestlink.Link` and `nestdaemon.Run` connected in one process with a configured browser runner
- **WHEN** `BrowserTabs`, `BrowserSnapshot`, and `BrowserAct` are called through `nest.Browser`
- **THEN** the calls traverse the reverse tunnel and return the tabs, `@e1..@eN` snapshot, optional Set-of-Marks JPEG bytes, and batched action result

### Requirement: Server virtual-display screen operations over nest
`internal/nest` SHALL define the 3-method `nest.Screen` interface (`ScreenWindows`, `ScreenSnapshot`, `ScreenAct`, `A-4`), served over `duq.nest.v1.NestService` by `internal/nest/daemon` and `internal/nest/host` via `github.com/duq-ecosystem/cua/desktop` when a virtual display (`DISPLAY` / `WAYLAND_DISPLAY`, such as `Xvfb`) is active on the server host, and returning `codes.FailedPrecondition` when none is running.

#### Scenario: Pipeline: Nest link and daemon serve ScreenWindows, ScreenSnapshot, and ScreenAct
- **GIVEN** `nestlink.Link` and `nestdaemon.Run` connected in one process
- **WHEN** `ScreenWindows`, `ScreenSnapshot`, and `ScreenAct` are called with an active screen runner and with a displayless host
- **THEN** the active runner returns windows, `@e1..@eN` UI tree + JPEG bytes, and `ActResult`, while the displayless host returns `FailedPrecondition`

### Requirement: Server file streaming and directory listing over nest
`internal/nest` SHALL define the 4-method `nest.Files` interface (`StatPartial`, `ReadFile`, `WriteFile`, `ListDir`, `A-4`), served over `duq.nest.v1.NestService` by `internal/nest/daemon` and `internal/nest/host` reusing `pkg/node` and `pkg/node/local` without duplicating file streaming or `.duqpart` logic. `internal/nest/link` SHALL notify `OnConnect` subscribers on reverse-tunnel acceptance (`A-18`).

#### Scenario: Pipeline: Nest link and daemon stream ReadFile, WriteFile, StatPartial, and ListDir
- **GIVEN** `nestlink.Link` and `nestdaemon.Run` connected in one process with a configured file store and directory lister
- **WHEN** `OnConnect` is subscribed, the daemon connects, `ListDir` inspects a directory, and `WriteFile`, `StatPartial`, and `ReadFile` stream and resume a multi-chunk file with SHA-256 verification
- **THEN** `OnConnect` fires on tunnel acceptance without polling, `ListDir` returns the entries, interrupted writes preserve partial bytes reported by `StatPartial`, resumed `WriteFile` verifies full-file SHA-256 on commit, and `ReadFile` streams matching bytes and digest

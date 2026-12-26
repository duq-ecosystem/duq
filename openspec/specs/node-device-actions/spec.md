# node-device-actions Specification

## Purpose

Allows Duq to inspect directories and execute bounded shell commands on paired `duq-node` devices (Linux and Windows) over their authenticated reverse tunnels, with home-directory defaults, entry limits, timeouts, capped output streams, and direct built-in tools (`node_list_dir` and `node_exec`).

## Requirements

### Requirement: Directory listing and command execution RPCs on NodeService
`duq.node.v1.NodeService` SHALL define `ListDir` (returning `root_path`, `entries`, and `truncated`, defaulting empty `path` to home and `max_entries` to 500 capped at 50000) and `ExecCommand` (platform shell, timeout default 60s capped at 600s, stdout/stderr capped at 64 KiB each). `pkg/node` SHALL remain machine-free (`A-3`) via `ActionRunner` in `internal/node/host` and `pkg/node/local`.

#### Scenario: Pipeline: Node lists directory entries recursively and non-recursively with limit
- **WHEN** `LocalActions.ListDir` is called with empty or explicit path, `recursive` false or true, and `max_entries`
- **THEN** it resolves the root path, returns matching entries with metadata, stops at `max_entries`, and sets `truncated` when additional entries exist

#### Scenario: Pipeline: Node executes command with timeout and bounded output
- **WHEN** `LocalActions.ExecCommand` runs a shell command that prints exit status, exceeds the per-stream output cap, or runs past its timeout
- **THEN** it selects the platform shell (`sh -c` or `powershell -NoProfile -Command`), returns exit code with stdout/stderr capped at 64 KiB and `truncated=true`, or returns `context.DeadlineExceeded` on timeout

#### Scenario: Pipeline: Node rejects unconfigured actions and invalid exec arguments
- **WHEN** `ListDir` or `ExecCommand` is called on a node with nil `ActionRunner`, or `ExecCommand` receives an empty command
- **THEN** the node returns `codes.Unimplemented` or `codes.InvalidArgument` respectively

### Requirement: Core tunnel client and direct node_list_dir / node_exec tools
`nodes.DeviceActions` SHALL invoke `ListDir` and `ExecCommand` on connected nodes through `internal/nodes/link` over their authenticated reverse tunnels, mapping transport and context failures consistently with other `NodeService` calls. `internal/nodes/manager` SHALL expose built-in tools `node_list_dir` and `node_exec` (`Consequences: false`, no approval card) so Duq runs directory inspection and commands on paired nodes directly.

#### Scenario: Pipeline: Core executes ListDir and ExecCommand over reverse tunnel
- **WHEN** `link.Link.ListDir` and `link.Link.ExecCommand` are called for a connected node
- **THEN** the calls traverse the node's reverse tunnel and return resolved entries, exit code, stdout, stderr, and truncation flags

#### Scenario: Pipeline: Manager exposes node_list_dir and node_exec tools without approval
- **WHEN** the model inspects `manager.Manager.Tools()` and invokes `node_list_dir` and `node_exec`
- **THEN** both tools have `Consequences: false` and no approval `Card`, validate their inputs, resolve node slugs or UUIDs, and delegate directly to `nodes.DeviceActions`

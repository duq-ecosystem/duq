## MODIFIED Requirements

### Requirement: Directory listing and command execution RPCs on NodeService
`duq.node.v1.NodeService` SHALL define `ListDir` (returning `root_path`, `entries`, and `truncated`, defaulting empty `path` to home and `max_entries` to 500 capped at 5000) and `ExecCommand` (platform shell, timeout default 60s capped at 600s, stdout/stderr capped at 64 KiB each). `pkg/node` SHALL remain machine-free (`A-3`) via `ActionRunner` in `internal/node/host` and `pkg/node/local`.

#### Scenario: Pipeline: Node lists directory entries recursively and non-recursively with limit
- **WHEN** `LocalActions.ListDir` is called with empty or explicit path, `recursive` false or true, and `max_entries`
- **THEN** it resolves the root path, returns matching entries with metadata, stops at `max_entries`, and sets `truncated` when additional entries exist

#### Scenario: Pipeline: Node executes command with timeout and bounded output
- **WHEN** `LocalActions.ExecCommand` runs a shell command that prints exit status, exceeds the per-stream output cap, or runs past its timeout
- **THEN** it selects the platform shell (`sh -c` or `powershell -NoProfile -Command`), returns exit code with stdout/stderr capped at 64 KiB and `truncated=true`, or returns `context.DeadlineExceeded` on timeout

#### Scenario: Pipeline: Node rejects unconfigured actions and invalid exec arguments
- **WHEN** `ListDir` or `ExecCommand` is called on a node with nil `ActionRunner`, or `ExecCommand` receives an empty command
- **THEN** the node returns `codes.Unimplemented` or `codes.InvalidArgument` respectively

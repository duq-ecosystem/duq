## ADDED Requirements

### Requirement: Universal transfers across paired nodes and server nest
`internal/nodes/link` (`WithNestFiles`) and `internal/nodes/manager` SHALL stream single files and recursive directories with 1 MiB pipelined chunks, `.duqpart` resume, and end-to-end SHA-256 verification between any paired nodes (desktop or `FilesRoot`-scoped mobile nodes in `pkg/node/local`, which SHALL resolve relative `ListDir` and `ExecCommand` workdir paths within `root`) and `"nest"`.

#### Scenario: Pipeline: Core streams files and directories between paired nodes and server nest
- **WHEN** `node_transfer` copies files and directories from a paired node (such as `laptop` or `phone`) to `"nest"` and from `"nest"` back to a paired node, including resuming from a partial `.duqpart` offset
- **THEN** `link.Link` routes `"nest"` file and directory operations through `nest.Files` without buffered full-file memory, verifies SHA-256 end-to-end, and completes both directions

#### Scenario: Pipeline: Scoped local actions resolve relative directory and workdir paths within FilesRoot
- **WHEN** `local.NewActions(root)` runs `ListDir` or `ExecCommand` with empty, relative (`"photos/2026"`, `"."`), or escaping (`"../escape"`) paths on a `FilesRoot`-scoped mobile node
- **THEN** empty and relative paths resolve inside `root` while traversal outside `root` is rejected

### Requirement: Reactive waiting and event-driven auto-resume on endpoint disconnect
When an endpoint (paired node or `"nest"`) is offline or disconnects (`ErrNotConnected`, `ErrDisconnected`, tunnel drop), `internal/nodes/manager` SHALL set `TransferWaiting = "waiting"`, persist `"waiting"` in `node_transfers`, update `ProgressHandle` without `Fail`/`Notify`, and resume reactively on `OnConnect` (`A-18`) from `.duqpart` and remaining files, failing immediately on non-disconnect errors.

#### Scenario: Pipeline: File and directory transfers pause in waiting on offline or disconnected endpoints and auto-resume on tunnel connect
- **WHEN** a file or directory transfer starts with an offline node or `"nest"` or loses an endpoint mid-transfer, and the missing endpoint(s) later connect and fire `OnConnect`
- **THEN** the transfer enters `waiting` (persisted in `node_transfers`, reported by `node_transfer_status` with `waiting_for`, and reflected on `ProgressHandle` without `Fail` or failure `Notify`), resumes reactively on `OnConnect` without timers or polling, and completes from `.duqpart` / remaining files with a single completion `Done` and `Notify`

## MODIFIED Requirements

### Requirement: Background transfer progress status and cancellation
`internal/nodes/link` SHALL emit progress from `StatPartial` offsets and relayed chunks (`TotalSize`, `via = "relay"`). `internal/nodes/manager` SHALL keep active (`running`, `waiting`) and up to 50 recent finished transfers, update `channel.ProgressHandle`, notify on completion, non-disconnect failure, or cancel, and expose `node_transfer_status` and `node_transfer_cancel` (`Consequences: false`, canceling `running` and `waiting`).

#### Scenario: Pipeline: Link relay emits progress from StatPartial offset and streamed chunks
- **WHEN** `link.Link.Transfer` runs with `nodes.WithTransferProgress` on a transfer resuming from a non-zero `StatPartial` offset
- **THEN** the callback receives the initial offset with `via = "relay"` and subsequent cumulative byte counts with `TotalBytes` from `FileChunk.TotalSize`

#### Scenario: Pipeline: node_transfer returns immediately runs in background updates progress and notifies completion
- **WHEN** `node_transfer` starts a transfer while `StartProgress` and `Notify` are configured and `Files.Transfer` blocks on a gate before emitting progress and finishing
- **THEN** `node_transfer` returns immediately with `started transfer <id>: ...`, the progress handle receives updates with computed rate and ETA followed by `Done`, and `Notify` receives the completion summary with bytes, SHA-256, and `via`

#### Scenario: Pipeline: node_transfer failure and cancel update progress handle and notify outcome
- **WHEN** one background transfer fails with a non-disconnect error and active `running` or `waiting` transfers are explicitly canceled via `node_transfer_cancel`
- **THEN** the failed transfer marks status `failed`, calls `Fail` and `Notify` with the failure message, and each canceled transfer marks status `canceled`, calls `Fail` and `Notify` with the cancellation message using the core context

#### Scenario: Pipeline: node_transfer_status lists active and recent transfers with progress metrics
- **WHEN** `node_transfer_status` is called with or without `transfer_id`
- **THEN** omitting `transfer_id` lists active (`running` and `waiting`, naming awaited endpoints) transfers before recent finished transfers with state, percentage, bytes, and `via`, specifying a known `transfer_id` returns that transfer, and an unknown `transfer_id` returns an error result

#### Scenario: Pipeline: node_transfer_cancel stops an active transfer and rejects finished or unknown IDs
- **WHEN** `node_transfer_cancel` is called for a `running` transfer, a `waiting` transfer, a completed transfer, an empty ID, and an unknown ID
- **THEN** both `running` and `waiting` transfer contexts are canceled and return confirmation, while completed, empty, and unknown IDs return error results

### Requirement: Transfer persistence and auto-resume across core restarts
`internal/nodes/postgres` SHALL persist active transfers in the `node_transfers` table via `nodes.TransferStore`. `internal/nodes/manager` SHALL persist active transfers in `running` or `waiting`, update terminal state on completion, non-disconnect failure, or explicit cancel, preserve `running` and `waiting` across core shutdown (`Close`), and reload and resume persisted `running` and `waiting` transfers via `ResumePending` under their original IDs.

#### Scenario: Pipeline: Running transfers persist across shutdown and auto-resume on restart
- **WHEN** `Manager` has `Transfers` configured, has transfers in `running` and `waiting`, shuts down via `Close()`, and a new `Manager` calls `ResumePending`
- **THEN** `Close()` leaves the persisted rows in `running` and `waiting` without calling `Fail` or `Notify`, `ResumePending` restores both under their original IDs without duplicating active jobs, and completion, failure, or explicit cancel updates the persisted state

#### Scenario: Pipeline: Postgres transfer store persists updates and lists running transfers
- **WHEN** `nodes/postgres.Store` saves `running`, `waiting`, and terminal transfers, updates state, and calls `ListRunningTransfers`
- **THEN** `ListRunningTransfers` returns only non-terminal rows in state `running` or `waiting` ordered by `created_at` and `id` with full source, destination, and flag fidelity

# node-file-transfer Specification

## Purpose

Streams files of any size (including multi-gigabyte files) chunk by chunk between paired `duq-node` devices over their authenticated reverse tunnels, with constant memory usage, high-throughput pipelined 1 MiB streaming, automatic resume after disconnects, end-to-end SHA-256 verification, atomic writes, and direct execution via the `node_transfer` tool.

## Requirements

### Requirement: Streaming file RPCs on NodeService
`duq.node.v1.NodeService` SHALL define `ReadFile` (1 MiB chunks from `offset` with full-file SHA-256), `WriteFile` (resumable `.duqpart` writes from `offset`, atomic rename, overwrite guard, and full-file SHA-256 check), and `StatPartial` (persisted `.duqpart` byte offset). `internal/node` SHALL remain machine-free (`A-3`) via `FileStore` in `internal/node/host`.

#### Scenario: Pipeline: Node streams file read and atomic write with SHA-256 verification
- **WHEN** `ReadFile` streams a multi-chunk file from a source node and `WriteFile` receives it on a destination node
- **THEN** the destination writes atomically without buffering the whole file in memory, verifies the SHA-256 digest, and reports exact bytes written

#### Scenario: Pipeline: Interrupted transfer resumes from partial bytes and verifies full-file SHA-256
- **WHEN** a transfer is interrupted after partial bytes are written and later retried
- **THEN** the destination preserves its `.duqpart` file, `StatPartial` reports the persisted offset, `ReadFile` and `WriteFile` resume from that offset, and the destination verifies the full-file SHA-256 before atomic rename

#### Scenario: Pipeline: WriteFile rejects digest mismatch and cleans temporary file
- **WHEN** `WriteFile` receives a final SHA-256 digest that does not match the streamed bytes
- **THEN** the node aborts the write, removes the temporary file, and returns an error without creating or overwriting the target file

### Requirement: Core streaming relay and node_transfer tool
`nodes.FileTransfer` SHALL stream files between connected nodes via `internal/nodes/link` with bounded pipelining, resume from `StatPartial`, and optional progress via `nodes.WithTransferProgress`. `internal/nodes/manager` SHALL expose `node_transfer` (`Consequences: false`) to launch transfers asynchronously and return `transfer_id` immediately.

#### Scenario: Pipeline: Core relays streaming file transfer between two nodes
- **WHEN** `link.Link.Transfer` copies a file from node A to node B
- **THEN** chunks stream end-to-end between their reverse tunnels with matching SHA-256 and exact byte count

#### Scenario: Pipeline: Manager exposes node_transfer tool without approval
- **WHEN** the model invokes `node_transfer` with source and destination nodes and paths
- **THEN** the tool runs immediately (`Consequences: false`) without an approval card, validates arguments, starts the background transfer via `nodes.FileTransfer`, and returns `transfer_id` immediately

### Requirement: Background transfer progress status and cancellation
`internal/nodes/link` SHALL emit progress from non-zero `StatPartial` offsets and relayed chunks (`TotalSize`, `via = "relay"`). `internal/nodes/manager` SHALL keep active and up to 50 recent finished transfers, update `channel.ProgressHandle` with rate and ETA, notify on completion, failure, or explicit cancel, and expose `node_transfer_status` and `node_transfer_cancel` (`Consequences: false`).

#### Scenario: Pipeline: Link relay emits progress from StatPartial offset and streamed chunks
- **WHEN** `link.Link.Transfer` runs with `nodes.WithTransferProgress` on a transfer resuming from a non-zero `StatPartial` offset
- **THEN** the callback receives the initial offset with `via = "relay"` and subsequent cumulative byte counts with `TotalBytes` from `FileChunk.TotalSize`

#### Scenario: Pipeline: node_transfer returns immediately runs in background updates progress and notifies completion
- **WHEN** `node_transfer` starts a transfer while `StartProgress` and `Notify` are configured and `Files.Transfer` blocks on a gate before emitting progress and finishing
- **THEN** `node_transfer` returns immediately with `started transfer <id>: ...`, the progress handle receives updates with computed rate and ETA followed by `Done`, and `Notify` receives the completion summary with bytes, SHA-256, and `via`

#### Scenario: Pipeline: node_transfer failure and cancel update progress handle and notify outcome
- **WHEN** one background transfer fails with an error and another is explicitly canceled via `node_transfer_cancel`
- **THEN** the failed transfer marks status `failed`, calls `Fail` and `Notify` with the failure message, and the canceled transfer marks status `canceled`, calls `Fail` and `Notify` with the cancellation message using the core context

#### Scenario: Pipeline: node_transfer_status lists active and recent transfers with progress metrics
- **WHEN** `node_transfer_status` is called with or without `transfer_id`
- **THEN** omitting `transfer_id` lists active transfers before recent finished transfers with state, percentage, bytes, and `via`, specifying a known `transfer_id` returns that transfer, and an unknown `transfer_id` returns an error result

#### Scenario: Pipeline: node_transfer_cancel stops an active transfer and rejects finished or unknown IDs
- **WHEN** `node_transfer_cancel` is called for an active transfer, a completed transfer, an empty ID, and an unknown ID
- **THEN** the active transfer context is canceled and returns confirmation, while completed, empty, and unknown IDs return error results

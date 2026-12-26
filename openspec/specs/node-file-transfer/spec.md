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
`nodes.FileTransfer` SHALL stream files between connected nodes through `internal/nodes/link` using a bounded pipelined relay without buffering the file in memory or persisting file bytes in Postgres, automatically retrying and resuming from `StatPartial` after transient disconnects. `internal/nodes/manager` SHALL expose the built-in `node_transfer` tool (`Consequences: false`) so Duq transfers files between paired nodes directly without passing through the approval service.

#### Scenario: Pipeline: Core relays streaming file transfer between two nodes
- **WHEN** `link.Link.Transfer` copies a file from node A to node B
- **THEN** chunks stream end-to-end between their reverse tunnels with matching SHA-256 and exact byte count

#### Scenario: Pipeline: Manager exposes node_transfer tool without approval
- **WHEN** the model invokes `node_transfer` with source and destination nodes and paths
- **THEN** the tool runs immediately (`Consequences: false`) without an approval card and executes the streaming transfer via `nodes.FileTransfer`

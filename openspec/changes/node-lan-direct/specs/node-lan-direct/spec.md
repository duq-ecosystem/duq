# node-lan-direct Specification

## Purpose

Accelerates file transfers between paired `duq-node` devices on the same LAN using an ephemeral, SPKI-pinned TLS 1.3 direct connection authenticated by a coordinator-issued one-time token, while keeping transparent fallback to the VPS relay, identical `.duqpart` resume semantics, end-to-end SHA-256 verification, and route reporting (`via=lan` or `via=relay`) through `node_transfer`.

## ADDED Requirements

### Requirement: Ephemeral TLS 1.3 direct LAN transport on NodeService
`duq.node.v1.NodeService` SHALL define `OpenDirectRead` (candidate IPv4 `addresses`, ephemeral SHA-256 `tls_pin`, `total_size`, `mode`) and server-streaming `PullDirect` (`PullDirectProgress` ending with `done=true`, `bytes_written`, `sha256`). Sources authenticate a one-time token on a one-shot TLS 1.3 listener; receivers verify the SPKI pin, resume from `.duqpart`, and check full-file SHA-256. `internal/node` SHALL remain machine-free (`A-3`).

#### Scenario: Pipeline: Source node opens ephemeral TLS listener with SPKI pin and local addresses
- **WHEN** `OpenDirectRead` is called with a valid absolute file path, non-negative offset, and one-time token
- **THEN** the source node validates the file and offset, binds an ephemeral listener, returns private/non-loopback IPv4 candidate addresses (with loopback fallback last), a valid SHA-256 SPKI pin, file size, and mode, and accepts only one connection within `ttl_seconds`

#### Scenario: Pipeline: Receiver pulls file directly over TLS 1.3 with token check, progress, resume, and SHA-256 verification
- **WHEN** `PullDirect` connects to a source node's ephemeral TLS 1.3 listener with a matching pin and token, including from a non-zero `.duqpart` offset
- **THEN** it hashes the existing prefix, streams remaining chunks directly, emits progress updates and a final `done=true` message with full-file SHA-256, and atomically commits the destination file

#### Scenario: Pipeline: Receiver rejects invalid SPKI pin, wrong token, and digest mismatch
- **WHEN** `PullDirect` encounters a mismatched SPKI pin, a wrong token, or a corrupted final SHA-256 digest
- **THEN** it refuses the untrusted peer with `Unavailable` (for pin/token failure) or aborts and removes `.duqpart` with `DataLoss` (for digest mismatch) without committing the target file

### Requirement: Core direct LAN coordination with transparent VPS relay fallback
`internal/nodes/link` SHALL try direct LAN transfer before opening the VPS relay by issuing a 256-bit token via `OpenDirectRead` and streaming `PullDirect`. When either RPC is `Unimplemented`, `OpenDirectRead` is `Unavailable`, or `PullDirect` is `Unavailable` at zero progress, the core SHALL fall back to the VPS relay. `nodes.TransferResult.Via` and `node_transfer` SHALL report `lan` or `relay`.

#### Scenario: Pipeline: Core transfers via direct LAN when reachable and reports via=lan
- **WHEN** both nodes support `OpenDirectRead` and `PullDirect` and the receiver completes the direct TLS transfer
- **THEN** `link.Link.Transfer` succeeds without opening `ReadFile`/`WriteFile` relay streams and returns `TransferResult` with `Via: "lan"`

#### Scenario: Pipeline: Core falls back transparently to VPS relay when LAN is unavailable and reports via=relay
- **WHEN** `OpenDirectRead` or `PullDirect` returns `Unimplemented` or fails with `Unavailable` at zero progress
- **THEN** `link.Link.Transfer` transparently relays the file through `ReadFile`/`WriteFile` and returns `TransferResult` with `Via: "relay"`

#### Scenario: Pipeline: Manager node_transfer output reports transfer route via=lan or via=relay
- **WHEN** the model calls `node_transfer` and the transfer finishes with `Via: "lan"` or `Via: "relay"`
- **THEN** the tool response includes `via=lan` or `via=relay` alongside byte count and SHA-256 digest

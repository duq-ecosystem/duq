# node-lan-direct

## Why

File transfers between paired `duq-node` devices currently relay every byte through the VPS core (`P-1`), even when the source and destination devices sit on the same LAN. Direct peer-to-peer LAN transfers with ephemeral TLS 1.3 and a coordinator-issued one-time token deliver full LAN throughput while keeping transparent fallback to the VPS relay whenever nodes cannot reach each other directly.

## What Changes

- Add `OpenDirectRead` and server-streaming `PullDirect` RPCs (plus request/response/progress messages) to `duq.node.v1.NodeService` in `proto/duq/node/v1/node.proto` and regenerate Go, Connect, and TypeScript stubs.
- Implement ephemeral TLS 1.3 LAN transport in `internal/node/host/direct.go` (keeping socket creation in `internal/node/host/readiness.go` and `internal/node` machine-free per `A-3`) with one-shot ECDSA P-256 self-signed cert, SHA-256 SPKI pinning, constant-time 256-bit token authentication, chunked streaming with 1 MiB buffers, prefix hashing for `.duqpart` resume, progress callbacks, and SHA-256 verification.
- Add `DirectTransfer` port interface and RPC handlers in `internal/node/direct.go`, and wire `hostDirectTransfer` in `cmd/duq-node`.
- Add `Via` field to `nodes.TransferResult` in `internal/nodes/nodes.go`.
- Add direct LAN coordination in `internal/nodes/link/direct.go` with a single call from `internal/nodes/link/files.go`, trying direct LAN first and transparently falling back to VPS relay on `Unimplemented` or zero-progress `Unavailable`.
- Report `via=lan` or `via=relay` in the `node_transfer` tool result in `internal/nodes/manager/tools.go`.

## Impact

- Affected specs: `node-lan-direct` (new).
- Affected code: `proto/duq/node/v1/node.proto`, `internal/gen/duq/node/v1/`, `web/src/gen/duq/node/v1/`, `internal/node/host/`, `internal/node/`, `cmd/duq-node/`, `internal/nodes/`, `internal/nodes/link/`, `internal/nodes/manager/`.

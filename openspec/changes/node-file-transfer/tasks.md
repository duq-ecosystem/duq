## 1. Protobuf and Code Generation

- [x] 1.1 Add `ReadFile` and `WriteFile` streaming RPCs and messages to `proto/duq/node/v1/node.proto` and regenerate Go and TypeScript code.

## 2. Node Daemon and Host FileStore

- [x] 2.1 Define `FileStore`, `FileMeta`, and `AtomicWriter` in `internal/node/files.go` and implement `ReadFile` and `WriteFile` handlers with 256 KiB chunking and SHA-256 verification.
- [x] 2.2 Implement `LocalFiles` in `internal/node/host/files.go` (atomic temp file + rename, overwrite guard, cleanup on abort) and wire it in `cmd/duq-node/node.go`.

## 3. Core Port, Relay, and `node_transfer` Tool

- [x] 3.1 Add `nodes.TransferResult` and `nodes.FileTransfer` interface in `internal/nodes/nodes.go`.
- [x] 3.2 Implement `Link.Transfer` chunked streaming relay in `internal/nodes/link/files.go`.
- [x] 3.3 Add `Manager.Transfer` and `node_transfer` tool (`Consequences: true`) in `internal/nodes/manager`, wired in `cmd/duq/node_install.go` and `cmd/duq/core.go`.

## 4. Telegram Real Limits

- [x] 4.1 Raise `DUQ_MEDIA_MAX_BYTES` default to 20 MiB (`20971520`), add `DUQ_MEDIA_SEND_MAX_BYTES` default 50 MiB (`52428800`), and raise `maxGRPCMessageBytes` to 64 MiB.

## 5. Tests, Verification, Deployment, and Archival

- [x] 5.1 Add unit tests for `internal/node`, `internal/node/host`, `internal/nodes/link`, and `internal/nodes/manager`.
- [x] 5.2 Run `openspec validate --all --strict`, `buf lint`, `buf breaking`, `go test -race`, and `go test ./test/specs`.
- [ ] 5.3 Open PR, confirm CI passes within 3 minutes, merge, verify deploy, archive OpenSpec change, and update board.

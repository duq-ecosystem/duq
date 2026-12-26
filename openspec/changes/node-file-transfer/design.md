# Design: node-file-transfer

## Decisions

1. **Constant-memory chunked gRPC relay (256 KiB chunks)**: `duq-node` streams files over its existing authenticated TLS 1.3 `grpctunnel` reverse tunnel (`ReadFile` / `WriteFile`). Core (`internal/nodes/link`) pipes each received `FileChunk` directly into `WriteFileRequest` without accumulating file bytes in memory, Postgres, or LLM context. HTTP/2 stream flow control provides natural backpressure for multi-gigabyte transfers.
2. **End-to-end integrity and atomic writes**: Source computes SHA-256 on the fly and emits it with `eof: true`. Destination writes to a sibling temporary file (`os.CreateTemp` in target directory), computes SHA-256 on the fly, verifies digest match, syncs/closes, and atomically renames (`os.Rename`). On overwrite=false when target exists, destination fails fast before streaming data. On any error or cancellation, the temporary file is removed.
3. **Machine-free `internal/node` (`A-3`)**: `internal/node` defines `FileStore` and `AtomicWriter` interfaces using `io` only. `internal/node/host` implements `LocalFiles()` using `os` and `path/filepath`, wired in `cmd/duq-node/node.go`.
4. **Owner-approved tool (`A-12`)**: `node_transfer` is registered in `internal/nodes/manager` with `Consequences: true` and an approval card showing source node/path and destination node/path.
5. **Telegram Bot API real ceilings**: `DUQ_MEDIA_MAX_BYTES` defaults to `20971520` (20 MiB) for inbound Telegram downloads, `DUQ_MEDIA_SEND_MAX_BYTES` defaults to `52428800` (50 MiB) for outbound `send_file`, and internal engine gRPC max message size rises to `64 << 20` (64 MiB).

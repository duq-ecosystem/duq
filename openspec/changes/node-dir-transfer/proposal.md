# node-dir-transfer

## Why

Transferring games, mod packs, and project folders between paired `duq-node` devices (for example, Linux to Windows) currently requires issuing one `node_transfer` call per file. Adding recursive directory transfer directly to `node_transfer` preserves the folder hierarchy across platforms, aggregates progress into a single live channel message, handles directories larger than the single-call `ListDir` limit via BFS pagination, and reuses existing `.duqpart` resume, SHA-256 verification, and automatic LAN-direct/VPS relay transport for every file.

## What Changes

- Extend `node_transfer` in `internal/nodes/manager/tools.go` with an optional `recursive` boolean parameter and automatic directory detection when `Dependencies.Actions` is configured.
- Add `StartTransferWithOptions` while keeping `StartTransfer` backward-compatible (both auto-detect directories when `Actions` is set).
- Implement directory transfer orchestration in `internal/nodes/manager/dir_transfer.go`:
  - Probe `source_path` via `ListDir(ctx, src, srcPath, true, maxDirEntries, ...)`; when `recursive` is false and listing fails (not a directory or unavailable), fall back to single-file transfer; when `recursive` is true, fail explicitly.
  - When recursive `ListDir` returns `Truncated: true`, walk subdirectories breadth-first via non-recursive `ListDir` calls (keeping `proto/` and `node-device-actions` unchanged and compatible with already-deployed nodes). Fail explicitly if a single flat directory exceeds `maxDirEntries` (5000).
  - Compute safe relative paths (rejecting empty, `.`, or `..` segments) and join destination paths with the destination OS separator (`\` for Windows paths containing `\` or a drive prefix such as `C:\`, `/` otherwise).
  - Transfer regular files sequentially via `Dependencies.Files.Transfer` (reusing LAN-direct, VPS relay fallback, `.duqpart` resume, and SHA-256 verification) under a single aggregated `ProgressHandle` showing `files_done/files_total`, current file, aggregate bytes, rate, ETA, and transport route (`lan`, `relay`, or `lan+relay`).
  - Handle empty directories as immediate success (`0 files, 0 bytes`), honor `node_transfer_cancel` and core shutdown cleanly, and emit completion/failure/cancel notifications.
- Extend `TransferJob` and `node_transfer_status` formatting with `IsDir`, `FilesDone`, `FilesTotal`, and `CurrentFile`.

## Impact

- Affected specs: `node-file-transfer` (delta with added requirement).
- Affected code: `internal/nodes/manager/dir_transfer.go`, `internal/nodes/manager/transfers.go`, `internal/nodes/manager/tools.go`, and unit tests in `internal/nodes/manager/`.
- No changes to `proto/`, `internal/gen/`, `web/`, or `internal/node/`.

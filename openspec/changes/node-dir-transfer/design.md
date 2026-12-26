# Design: node-dir-transfer

## Detection and listing flow

`internal/nodes/manager` remains completely machine-free (`A-3`) and requires no changes to `proto/` or `internal/node`:

1. `StartTransferWithOptions` validates nodes, paths, and `Files`. When `recursive` is true and `Actions` is nil, it fails synchronously so callers get immediate feedback.
2. In the background goroutine (`runTransfer`):
   - If `Actions` is nil, run the single-file transfer path directly.
   - Otherwise, call `Actions.ListDir(ctx, src, srcPath, true, maxDirEntries, reqID)` with `maxDirEntries = 5000` (matching `host.MaxDirEntriesLimit` and staying well below gRPC's 4 MiB message limit).
   - If `ListDir` returns an error:
     - If `ctx.Err() != nil`, finalize as canceled/shutdown without touching `Files.Transfer`.
     - If `recursive` is true, finalize as failed with that error.
     - Otherwise, fall back to the single-file transfer path (`runFileTransfer`).
   - If `ListDir` returns `Truncated: true`, fall back to BFS non-recursive `ListDir(subdir, false, maxDirEntries)` calls using a visited set. If any single directory still returns `Truncated: true`, fail explicitly with `errDirTooLarge` (never silently drop files and never fall back to single-file transfer).
3. Filter regular files (`!entry.IsDir`), derive normalized relative paths from `res.RootPath` (falling back to `srcPath`), reject malformed or traversal segments (`""`, `"."`, `".."`), and sort by relative path for deterministic progress and ordering.

## Cross-platform path joining

- Relative paths are extracted using the source entry's path relative to `root`, supporting `/` and `\` separators and case-insensitive prefix matching only on Windows drive roots (`X:\` or `X:/`).
- Destination paths use `\` when `dest_path` contains `\` or starts with a Windows drive prefix (`X:`, `X:\`, `X:/`), and `/` otherwise. Trailing separators on `dest_path` are trimmed before joining so root and non-root destinations never double separators.
- Source reads pass `entry.Path` directly as returned by the source node's `ListDir`.

## Progress aggregation, status, and outcome

- `ProgressHandle` uses title `📁 <src> → <dst>: <dirBase(srcPath)> (<N> files)`.
- Files run sequentially through `Dependencies.Files.Transfer` so progress order stays deterministic and TLS/relay load stays bounded.
- Aggregate byte progress is `completedBytes + currentFileTransferred` against `totalBytes` (growing `totalBytes` if a file exceeds the listed size), with `Detail` formatted as `file <i>/<N> · <relPath>` plus optional ` · via <route>`.
- Track `usedLAN` and `usedRelay` across files to report `lan`, `relay`, or `lan+relay`.
- `TransferJob` exposes `IsDir`, `FilesDone`, `FilesTotal`, and `CurrentFile`, rendered by `node_transfer_status` without changing single-file output format.
- Empty directories complete immediately with `0 files (0 bytes)`.
- Cancel and shutdown interrupt the active file context and stop the loop before starting the next file.

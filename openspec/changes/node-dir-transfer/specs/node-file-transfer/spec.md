## ADDED Requirements

### Requirement: Recursive directory transfer via node_transfer
`internal/nodes/manager` SHALL support transferring directories via `node_transfer` (auto-detected when `Actions` is set, enforced when `recursive: true`), preserving nested paths across Linux and Windows, paginating truncated listings via BFS `ListDir`, streaming files sequentially through `nodes.FileTransfer`, aggregating live progress and `node_transfer_status` metrics, and honoring `node_transfer_cancel` and shutdown.

#### Scenario: Pipeline: Directory transfer copies nested files cross-platform with aggregated progress and notifies completion
- **WHEN** `node_transfer` transfers a Linux directory containing nested files to a Windows destination path (and vice versa) across `lan` and `relay` routes while `StartProgress` and `Notify` are configured
- **THEN** destination paths use the target platform separator without double slashes or traversal segments, each file streams via `Files.Transfer`, the single progress handle reports aggregated bytes and `file i/N`, `node_transfer_status` shows `files_done/files_total`, and `Notify` reports total files, bytes, and combined route (`lan`, `relay`, or `lan+relay`)

#### Scenario: Pipeline: Directory transfer handles empty directories, BFS pagination, and flat directory limit
- **WHEN** a source directory is empty, or its recursive `ListDir` returns `Truncated: true` across multiple subdirectories, or a single flat directory returns `Truncated: true`
- **THEN** empty directories complete immediately with `0 files (0 bytes)`, multi-subdirectory trees enumerate all files via non-recursive BFS `ListDir`, and an oversized single flat directory fails explicitly without dropping files or falling back to single-file transfer

#### Scenario: Pipeline: Directory transfer falls back to single file or fails explicitly when recursive is set
- **WHEN** `ListDir` fails because `source_path` is a regular file or actions are unavailable, with `recursive` false versus `recursive` true (including nil `Actions`)
- **THEN** non-recursive calls transparently fall back to single-file transfer, while `recursive: true` returns an error without starting a single-file transfer

#### Scenario: Pipeline: Directory transfer stops on cancel and reports file-level failure
- **WHEN** an active directory transfer is canceled via `node_transfer_cancel`, stopped by core shutdown, or encounters a file transfer error mid-directory
- **THEN** cancel stops further files, sets status `canceled`, calls `Fail` and `Notify`, shutdown sets status `canceled` without calling `Fail` or `Notify`, and a file error sets status `failed` and reports the failing relative path and completed file count

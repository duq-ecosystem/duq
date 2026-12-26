# node-device-actions

## Why

Duq can already transfer files between paired `duq-node` devices, but it cannot inspect directories or run shell commands on those devices over the reverse tunnel. Autonomous setup and maintenance workflows on paired Linux and Windows nodes need bounded directory listing and command execution.

## What Changes

- Add `ListDir` and `ExecCommand` RPCs (plus `DirEntry`, `ListDirRequest`, `ListDirResponse`, `ExecCommandRequest`, `ExecCommandResponse`) to `duq.node.v1.NodeService` and regenerate Go, Connect, and TypeScript stubs.
- Add `nodes.DirEntry`, `nodes.ListDirResult`, `nodes.ExecResult`, and `nodes.DeviceActions` in `internal/nodes`.
- Implement host-side `LocalActions` in `internal/node/host` (keeping `internal/node` machine-free per `A-3`) with home-directory default, entry-count capping, cross-platform shell selection (`sh -c` on Unix, `powershell -NoProfile -Command` on Windows), timeout enforcement, and 64 KiB per-stream output capping.
- Implement `ActionRunner` handling in `internal/node` and wire `hostActionRunner` in `cmd/duq-node`.
- Implement `nodes.DeviceActions` on `*link.Link` in `internal/nodes/link`.
- Expose `node_list_dir` and `node_exec` built-in tools (`Consequences: false`, no approval card) in `internal/nodes/manager` and wire them in `cmd/duq`.

## Impact

- Affected specs: `node-device-actions` (new).
- Affected code: `proto/duq/node/v1/node.proto`, `internal/gen/duq/node/v1/`, `web/src/gen/duq/node/v1/`, `internal/nodes/`, `internal/nodes/link/`, `internal/nodes/manager/`, `internal/node/`, `internal/node/host/`, `cmd/duq/`, `cmd/duq-node/`.

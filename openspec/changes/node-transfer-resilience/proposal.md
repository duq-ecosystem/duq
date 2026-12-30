# Proposal: node-transfer-resilience

## Why

File and directory transfers (`node-file-transfer`) currently survive core server restarts via `node_transfers` in Postgres, yet fail permanently (`state = "failed"`) whenever a source or destination client device sleeps, loses Wi-Fi, or reboots for longer than ~65 seconds. In addition, `node_transfer` cannot read from or write to the server host itself (`"nest"`, `P-8`), forcing workarounds when moving files between the server and paired desktop or Android (`phone`) nodes, and owners have no visibility or cancel controls for active and recent transfers in `ClientService` or the Mini App (`A-26`).

## What Changes

- **Server `"nest"` and `FilesRoot`-scoped mobile streaming file and directory support (`proto/duq/nest/v1`, `pkg/node`, `pkg/node/local`, `internal/nest/*`, `internal/nodes/link`, `cmd/duq`):** Extend `duq.nest.v1.NestService` with `ReadFile`, `WriteFile`, `StatPartial`, and `ListDir` reusing `duq.node.v1` messages and `pkg/node` / `pkg/node/local` streaming handlers without duplicating 1 MiB chunking, `.duqpart` atomic resume, or SHA-256 verification, and share `FilesRoot` relative-path and escape validation across `local.NewFiles` and `local.NewActions` (`ListDir` and `ExecCommand` workdir). Expose `nest.Files` on `internal/nest`, implement it in `internal/nest/link` and `internal/nest/nesttest`, and route `"nest"` endpoints in `internal/nodes/link` so `node_transfer` and `node_list_dir` work across any pair of paired nodes (`laptop`, `pc`, `phone`) and `"nest"`.
- **Reactive `waiting` auto-pause and event-driven auto-resume (`internal/nodes/link`, `internal/nest/link`, `internal/nodes/manager`, `internal/nodes/postgres`):** Transition transfers encountering offline or disconnected endpoints (`ErrNotConnected`, `ErrDisconnected`, tunnel drop) into `TransferWaiting = "waiting"` without calling `Fail` or emitting a false failure `Notify`, persist `"waiting"` in `node_transfers` (existing `state TEXT NOT NULL` column in `0021_node_transfers.sql`; no new table or schema migration needed), update `channel.ProgressHandle` with the awaited endpoint(s), and resume reactively on reverse-tunnel acceptance events (`OnConnect`, `A-18` without polling) from `.duqpart` byte offsets and remaining directory files. Keep real filesystem, permission, overwrite, digest-mismatch, and flat-directory limit errors failing immediately (`state = "failed"`), support `node_transfer_cancel` on both `running` and `waiting`, and reload both `running` and `waiting` rows in `ResumePending`.
- **`ClientService` and Mini App transfer management (`proto/duq/client/v1`, `internal/client`, `cmd/duq`, `web/src/NodesScreens.tsx`):** Add `ListNodeTransfers` and `CancelNodeTransfer` to `ClientService` backed by a 2-method `client.NodeTransfers` port (`A-4`, `A-26`) delegating to `internal/nodes/manager`, and display active (`running`, `waiting`) and recent transfers with byte/file progress, speed, ETA, route (`lan`/`relay`), and cancellation on the Mini App `Nodes` screen (`docs/design-system.md`).

## Stored State & Deliberate Absences

- **Stored state:** Reuses the existing `node_transfers` table (`0021_node_transfers.sql`), storing `"waiting"` alongside `"running"`, `"completed"`, `"failed"`, and `"canceled"` in `node_transfers.state`. Partial file bytes remain in deterministic sibling `.<name>.duqpart` files on the destination host.
- **Deliberately absent:** No new Postgres table, no polling loop or periodic reconnect timer (`A-18`), no duplicate file-chunking or `.duqpart` logic outside `pkg/node` and `internal/node/host`, and no business logic in `internal/client` (`A-26`).

## Capabilities

### Modified Capabilities
- `nest`: Add streaming `ReadFile`, `WriteFile`, `StatPartial`, and `ListDir` over `NestService` (`nest.Files`) and tunnel-accept connection notifications.
- `node-file-transfer`: Route transfers universally across paired nodes and `"nest"`, add reactive `waiting` state with event-driven auto-resume on tunnel connect (`A-18`), persist and reload `waiting` alongside `running`, and cancel `waiting` transfers.
- `client-interface`: Expose `ListNodeTransfers` and `CancelNodeTransfer` on `ClientService` via `client.NodeTransfers` (`A-26`).
- `mini-app`: Render active (`running` / `waiting`) and recent node transfers with progress metrics and cancel actions on `NodesScreen`.

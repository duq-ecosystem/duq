# Design: node-transfer-resilience

## 1. Universal `"nest"` File Streaming Without Logic Duplication

- **Protobuf reuse (`proto/duq/nest/v1/nest.proto`):** Import `"duq/node/v1/node.proto"` (symmetric with `"duq/ui/v1/ui.proto"`) and declare `ReadFile`, `WriteFile`, `StatPartial`, and `ListDir` on `duq.nest.v1.NestService` using `duq.node.v1` request/response messages (`proto/buf.yaml` already lists `duq/nest/v1/nest.proto` and `duq/node/v1/node.proto` under shared RPC message exceptions).
- **Shared machine-free RPC handlers (`pkg/node`):** Export `DirLister` (1 method: `ListDir`), `ServeStatPartial`, `ServeReadFile`, `ServeWriteFile`, and `ServeListDir` from `pkg/node` so both `pkg/node`'s `NodeService` and `internal/nest/daemon`'s `NestService` execute the exact same 1 MiB chunked reader, `.duqpart` prefix hasher, atomic commit/pause/abort lifecycle, and directory entry mapper.
- **Host wiring (`internal/nest/host`, `internal/nest/daemon`, `cmd/duq`):** `internal/nest/host` exposes `NewFiles()` and `NewDirLister()` backed by `pkg/node/local.NewFiles("")` and `local.NewActions("")`, wired in `cmd/duq/outside.go` and passed into `nestdaemon.Config`.
- **Port & reverse-tunnel client (`internal/nest`, `internal/nest/link`, `internal/nest/nesttest`, `internal/nodes/link`):**
  - `internal/nest` defines stdlib-only `nest.Files` (4 methods: `StatPartial`, `ReadFile`, `WriteFile`, `ListDir`), `nest.FileReader` (2 methods), `nest.FileWriter` (2 methods), and `nest.ErrDigestMismatch` (`interfacebloat <= 5`, `deny: *machine`).
  - `internal/nest/link.Link` and `internal/nest/nesttest.Memory` implement `nest.Files` (verified by `nesttest.FilesContract`).
  - `internal/nodes/link.Link` accepts `link.WithNestFiles(nest.Files)` and routes `ListDir` and `Transfer` endpoints named `"nest"` through `nest.Files`, feeding `relayChunksPipelined` via thin `chunkReader`/`chunkWriter` adapters while keeping direct LAN TLS (`tryDirectTransfer`) for paired-node-to-paired-node transfers.

## 2. Event-Driven `waiting` State & Auto-Resume (`A-18`)

- **Reverse-tunnel connect events (`internal/nodes/link`, `internal/nest/link`):**
  - `nodes/link.Link.OnConnect(fn func(name string)) (unsubscribe func())` fires whenever `accept` completes `Accepted` (and optional `Info`/`Upsert`) on a node's reverse tunnel.
  - `nest/link.Link.OnConnect(fn func()) (unsubscribe func())` fires whenever `accept` completes `Accepted` on the nest reverse tunnel (`"nest"`).
  - When either endpoint of `nodes/link.Link.Transfer` is currently disconnected (`!l.endpointConnected(name)`), `Transfer` returns `nodes.ErrNotConnected` / `nodes.ErrDisconnected` immediately without blind backoff sleeps; short in-stream retry remains bounded to transient RPC drops while both tunnels stay open.
- **Manager state machine (`internal/nodes/manager`, `internal/nodes/postgres`):**
  - `TransferWaiting = "waiting"` is an active (non-terminal) state alongside `TransferRunning = "running"`. `TransferJob.WaitingFor` names the offline endpoint(s) (e.g. `"laptop"`, `"nest"`, `"laptop, pc"`).
  - `Dependencies` adds `NestConnected func() bool` and `OnConnect func(func(string)) func()` (leaving `Connected` paired-nodes-only so `nodes_list` never lists `"nest"` as a paired client device).
  - `Manager` maintains a mutex-guarded broadcast channel + sequence counter (`connectWatch`) signaled by `OnConnect`.
  - In `runTransfer`, before attempting a transfer or whenever `probeDirTransfer`, `listExistingSizes`, `runDirTransfer`, or `runFileTransfer` returns a disconnect error (`ErrNotConnected`, `ErrDisconnected`, or stream `io.EOF`/`io.ErrUnexpectedEOF` with an offline or unrefreshed tunnel), `Manager`:
    1. Marks `job.state = TransferWaiting` and `job.waitingFor`, resets `rateEstimator`/`rateBPS`/`eta`, persists `"waiting"` via `Transfers.UpdateTransferState`, and updates the existing `channel.ProgressHandle` with `"waiting for <endpoints>"` without calling `Fail` or `Notify`.
    2. Blocks in `select` on `<-ctx.Done()` or `<-waitCh` (zero timers, zero polling, `A-18`).
    3. Once both endpoints are online, transitions `job` back to `TransferRunning`, persists `"running"`, and resumes from `.duqpart` (`StatPartial`) and already-completed directory files.
  - Non-disconnect errors (missing file, permission denied, `overwrite=false`, post-retry `SHA-256` mismatch, flat directory > 50,000 entries) transition immediately to `TransferFailed` with `Fail` and `Notify`.
  - `CancelTransfer` cancels both `running` and `waiting` transfers (`TransferCanceled`).
  - `Close()` exits `running` and `waiting` goroutines silently without overwriting their persisted state, and `postgres.Store.ListRunningTransfers` selects `WHERE state IN ('running', 'waiting') ORDER BY created_at ASC, id ASC` so `ResumePending` restores both on core startup.

## 3. `ClientService` & Mini App (`A-26`)

- **`ClientService` (`proto/duq/client/v1/client.proto`, `internal/client`, `cmd/duq`):**
  - Add `ListNodeTransfers` and `CancelNodeTransfer` RPCs and `NodeTransfer` message.
  - Define 2-method `client.NodeTransfers` (`ListTransfers`, `CancelTransfer`, `interfacebloat <= 5`) wired via `client.WithNodeTransfers` on `nodeActionsAdapter` in `cmd/duq`, mapping empty ID to `invalid_argument`, unknown ID to `not_found`, and already-finished transfer to `failed_precondition`.
- **Mini App (`web/src/NodesScreens.tsx`):**
  - `NodesScreen` fetches `client.listNodeTransfers({})` (refreshing every 2s only while at least one transfer is `running` or `waiting`) and renders a `Transfers` section in `docs/design-system.md` tokens showing `<source> → <dest>` (resolving paired node display titles and `"nest"`), paths, status pill (`running`, `waiting`, `completed`, `failed`, `canceled`), progress bar, bytes/files, rate/ETA, route (`lan`/`relay`), awaited endpoint(s), and a confirmed `Cancel` action for `running` and `waiting` transfers.

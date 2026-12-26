# Design: `node-transfer-async`

## Mechanisms

1. **Context-carried progress hook (`internal/nodes/nodes.go`, `internal/nodes/link/files.go`):**
   - `WithTransferProgress(ctx, fn)` stores `fn func(TransferProgress)` under an unexported context key.
   - `ReportTransferProgress(ctx, p)` invokes the stored callback if present.
   - `transferOnce` emits `{BytesTransferred: offset, TotalBytes: 0, Via: "relay"}` when `probePartialOffset` returns `offset > 0`.
   - `relayChunksPipelined` tracks the latest positive `chunk.GetTotalSize()` and emits `{BytesTransferred: offset + relayed, TotalBytes: total, Via: "relay"}` after each successful `writeStream.Send`.
2. **In-memory transfer tracker (`internal/nodes/manager/transfers.go`):**
   - `Manager` owns a `*transferTracker` created in `New` with `baseCtx, cancelAll = context.WithCancel(deps.WorkCtx)` (defaulting `deps.WorkCtx` to `context.Background()` when nil), a `sync.Mutex`, a map of jobs keyed by `tr-<8hex>`, insertion order slice, and a `sync.WaitGroup`.
   - Completed/failed/canceled entries are capped at `maxRecentTransfers = 50`; running entries are never evicted.
   - `rateEstimator` keeps up to 64 `(at, bytes)` samples inside a 10-second sliding window using `Dependencies.Now`. The first sample sets the baseline so resumed transfers starting at `offset > 0` do not spike speed.
   - `ETA` is computed as `(total - current) / rate` when `total > current` and `rate > 0`.
3. **Lifecycle and notifications:**
   - `StartTransfer` validates `Files`, `source_node`, `dest_node`, and non-empty paths, registers the job, spawns `runTransfer` on `context.WithCancel(baseCtx)`, and returns immediately.
   - `runTransfer` opens a `channel.ProgressHandle` (when `StartProgress != nil`) titled `📦 <src> → <dst>: <basename>` (supporting both `/` and `\`). If opening the handle fails, the transfer proceeds without live progress updates.
   - On completion, failure, or explicit cancellation (when `baseCtx.Err() == nil`), `runTransfer` calls `handle.Done` or `handle.Fail` and `Notify` using `baseCtx` so explicit cancellation still updates/unpins the progress message and notifies Duq.
   - On core shutdown (`baseCtx.Err() != nil`), `runTransfer` marks the job `canceled` and skips `handle.Fail` and `Notify`.
   - `Manager.Close()` cancels `baseCtx` and waits on the tracker `WaitGroup`.
4. **Core wiring (`cmd/duq/core.go`, `cmd/duq/node_install.go`):**
   - `progressStarter` type-asserts `channels[0]` to `channel.ProgressReporter` and resolves the owner's address via `db.identity.Owner(ctx)`.
   - `s.notify` is passed to `nodesmanager.Dependencies.Notify`.
   - `s.nodesMgr.Close()` runs in `s.shutdown`.
5. **Architecture boundary (`.golangci.yaml`):**
   - `nodes-manager` allows `internal/channel` (stdlib-only port) and `internal/channel/channeltest` (tests only) while keeping `deny: *machine`.

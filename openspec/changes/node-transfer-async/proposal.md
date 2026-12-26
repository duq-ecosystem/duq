# Proposal: `node-transfer-async`

## Why

Previously, `node_transfer` executed `nodes.FileTransfer.Transfer` synchronously inside a single model step. Large multi-gigabyte transfers between paired nodes could block the engine step, hit step timeouts without telling the user what was happening, and gave Duq no way to inspect progress or cancel an active transfer.

## What Changes

1. **Optional transfer progress callback in `internal/nodes` and `internal/nodes/link`:**
   - Add `TransferProgress`, `WithTransferProgress`, and `ReportTransferProgress` in `internal/nodes/nodes.go` using `context.Context` so `nodes.FileTransfer` keeps its existing signature.
   - Emit progress from `internal/nodes/link/files.go` both immediately after `StatPartial` returns `offset > 0` (`TotalBytes: 0, Via: "relay"`) and after each chunk sent in `relayChunksPipelined` (`BytesTransferred: offset + relayed, TotalBytes: total, Via: "relay"`).
2. **Background transfer orchestration in `internal/nodes/manager`:**
   - Extend `manager.Dependencies` with `WorkCtx`, `Notify`, and `StartProgress` (`func(context.Context, string) (channel.ProgressHandle, error)`), plus `Manager.Close()` to cancel and wait for in-flight transfers on core shutdown.
   - Track active and up to 50 recent finished transfers in memory (`tr-<8hex>` IDs, rolling 10-second rate estimator using `Dependencies.Now`, ETA, state `running`/`completed`/`failed`/`canceled`, SHA-256, error, timestamps).
   - Update `node_transfer` (`Consequences: false`) to validate arguments, launch the transfer on a context derived from `WorkCtx`, immediately return `started transfer <id>: ...`, update `ProgressHandle` during transfer, and finalize `ProgressHandle` plus call `Notify` on completion, failure, or cancellation (skipping notifications during core shutdown).
   - Add `node_transfer_status` and `node_transfer_cancel` built-in tools (`Consequences: false`).
3. **Core wiring in `cmd/duq`:**
   - Wire `WorkCtx`, `s.notify`, and `progressStarter(channels[0], cfg.channel, db.identity)` into `nodesmanager.New`, and call `nodesMgr.Close()` during `s.shutdown`.
4. **Import rule update in `.golangci.yaml`:**
   - Permit `internal/nodes/manager` to import `internal/channel` (and `internal/channel/channeltest` in tests), remaining machine-free (`A-3`).

## What Is Stored

Nothing new is persisted in Postgres. Active and recent transfer entries live only in core process memory (bounded to 50 finished records alongside active transfers); resumable file state already persists on the destination node as `.duqpart`.

## Deliberately Absent

- Restart recovery of in-progress transfer metadata in Postgres (the user or model can re-invoke `node_transfer`, which automatically resumes from `.duqpart`).
- Approval cards for `node_transfer`, `node_transfer_status`, or `node_transfer_cancel`.
- Extra edit throttling in `internal/nodes/manager` (throttling stays in the channel implementation such as `internal/channel/telegram`).

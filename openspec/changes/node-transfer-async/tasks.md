# Tasks: `node-transfer-async`

## Code

- [x] Add `TransferProgress`, `WithTransferProgress`, and `ReportTransferProgress` in `internal/nodes/nodes.go`
- [x] Emit progress from `StatPartial` offset and `relayChunksPipelined` in `internal/nodes/link/files.go` with unit tests
- [x] Allow `internal/nodes/manager` to import `internal/channel` (and `internal/channel/channeltest` in tests) in `.golangci.yaml`
- [x] Implement background transfer manager (`StartTransfer`, `TransferStatus`, `CancelTransfer`, `Close`, rolling rate/ETA estimator) and `node_transfer_status`/`node_transfer_cancel` tools in `internal/nodes/manager/transfers.go`
- [x] Update `node_transfer` tool in `internal/nodes/manager/tools.go` to launch asynchronously and return `transfer_id` immediately
- [x] Wire `WorkCtx`, `Notify`, `StartProgress`, and `Close()` in `cmd/duq/core.go` and `cmd/duq/node_install.go`
- [x] Add unit tests covering all `Pipeline:` scenarios and error paths in `internal/nodes/link/files_test.go`, `internal/nodes/manager/transfer_test.go`, `internal/nodes/manager/transfers_test.go`, and `cmd/duq/core_test.go`
- [x] Verify `go test -short -race`, `test/specs`, `golangci-lint`, `govulncheck`, `gitleaks`, and `openspec validate --all --strict`

## Production verification

- [ ] Deploy merged PR to production and confirm healthy startup and core tests pass

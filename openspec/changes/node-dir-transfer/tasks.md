# Tasks

- [ ] Add `recursive` option to `node_transfer` tool schema and `StartTransferWithOptions` (keeping `StartTransfer` backward-compatible)
- [ ] Implement `internal/nodes/manager/dir_transfer.go` with auto-detection, BFS pagination, cross-platform path mapping, sequential file relay, aggregated progress, route combination, and cancel/error/empty handling
- [ ] Extend `TransferJob`, `trackedTransfer`, and `formatTransferJob` in `internal/nodes/manager/transfers.go` with directory progress fields
- [ ] Add comprehensive unit and `Pipeline:` spec tests in `internal/nodes/manager/dir_transfer_test.go` covering >= 85% of new lines
- [ ] Verify `openspec validate --all --strict`, `golangci-lint`, `go test -race -cover`, and `go test ./test/specs/...`

## Production verification

- [ ] Open PR, pass CI (< 3 min) and SonarCloud Quality Gate (>= 80% new coverage)
- [ ] Merge PR, confirm production deployment, archive OpenSpec change, and close `DUQ-37`

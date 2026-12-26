# Tasks

- [x] Add `OpenDirectRead` and `PullDirect` RPCs and messages to `proto/duq/node/v1/node.proto` and regenerate Go, Connect, and TS stubs
- [x] Add `Via` field to `nodes.TransferResult` in `internal/nodes/nodes.go`
- [x] Implement ephemeral TLS 1.3 LAN transport in `internal/node/host/direct.go` (and socket helpers in `internal/node/host/readiness.go`) with `net.Pipe()` unit tests
- [x] Add `DirectTransfer` interface and RPC handlers in `internal/node/direct.go`, wire `hostDirectTransfer` in `cmd/duq-node`, and add unit tests
- [x] Implement direct LAN coordination in `internal/nodes/link/direct.go` with minimal hook in `internal/nodes/link/files.go` and unit tests
- [x] Report `via=lan` / `via=relay` in `node_transfer` tool result in `internal/nodes/manager/tools.go` and update tests
- [x] Verify `buf lint`, `openspec validate --all --strict`, `golangci-lint`, unit tests with coverage, and `test/specs`

## Production verification

- [ ] Rebase onto `origin/master`, open PR, pass CI (< 3 min) and SonarCloud Quality Gate (>= 80% new coverage)
- [ ] Merge PR, confirm production deployment, archive OpenSpec change, and close `DUQ-36`

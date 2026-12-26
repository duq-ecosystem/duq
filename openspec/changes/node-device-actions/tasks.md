# Tasks

- [x] Add `ListDir` and `ExecCommand` RPCs and messages to `proto/duq/node/v1/node.proto` and regenerate Go/Connect/TS stubs
- [x] Implement `nodes.DeviceActions` port and value types in `internal/nodes/nodes.go`
- [x] Implement `host.LocalActions` in `internal/node/host/actions.go` with unit tests
- [x] Implement `ActionRunner` handlers in `internal/node/actions.go`, wire into `internal/node/node.go` and `cmd/duq-node/node.go`
- [x] Implement `ListDir` and `ExecCommand` on `*link.Link` in `internal/nodes/link/actions.go`
- [x] Add `node_list_dir` and `node_exec` tools in `internal/nodes/manager` and wire into `cmd/duq`
- [x] Verify `buf lint`, `openspec validate --all --strict`, `golangci-lint`, unit tests, and `test/specs`

## Production verification

- [ ] Merge PR after green CI (< 3 min) and SonarCloud Quality Gate (>= 80% new_coverage)
- [ ] Confirm deployment on production and archive OpenSpec change

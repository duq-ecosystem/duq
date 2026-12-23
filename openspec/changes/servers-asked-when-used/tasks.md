# Tasks: servers-asked-when-used

## PR 1: schema reader and honest `Changed()`

- [x] Add `toolschema.Read` and unit tests in `internal/toolschema`
- [x] Switch `manager.unreadable` and `discovery.search` to `toolschema.Read`; delete `discovery.fields`
- [x] Update `connectors.Session.Changed` contract, `connectorstest`, `internal/connectors/mcp`, and `lists.go`
- [x] Add unit tests for scenarios 8 and 9

## PR 2: lazy tool groups

- [x] Add `tools.Group`, `tools.Source`, group-splitting and single-lookup functions in `internal/tools` and `toolstest`; remove `Tool.Deferred` and `Tool.Group`
- [x] Update `internal/approval` to wrap `tools.Source` and use single lookup in `ExecuteApproved`
- [x] Update `internal/discovery` to wrap `tools.Source`, add `server` argument, concurrent reads, and `"failed"` reporting
- [x] Update `internal/connectors/manager` to implement `tools.Source`, read concurrently in `List`, and delete `served`
- [x] Update `internal/agent`, `cmd/duq`, and `docs/architecture.md` `A-12`
- [x] Add unit tests for scenarios 1–7 and 10–12

## Production verification

- [ ] A server's tools are read again after a restart
- [ ] The owner is told which tools of a server Duq does not offer
- [ ] A server keeps what a call told it for the next call
- [ ] Duq finds a tool of a connected server and uses it
- [ ] A model call no longer carries the servers' definitions

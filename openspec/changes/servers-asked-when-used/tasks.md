# Tasks: servers-asked-when-used

## PR 1: schema reader and honest `Changed()`

- [ ] Add `toolschema.Read` and unit tests in `internal/toolschema`
- [ ] Switch `manager.unreadable` and `discovery.search` to `toolschema.Read`; delete `discovery.fields`
- [ ] Update `connectors.Session.Changed` contract, `connectorstest`, `internal/connectors/mcp`, and `lists.go`
- [ ] Add unit tests for scenarios 8 and 9

## PR 2: lazy tool groups

- [ ] Add `tools.Group`, `tools.Source`, group-splitting and single-lookup functions in `internal/tools` and `toolstest`; remove `Tool.Deferred` and `Tool.Group`
- [ ] Update `internal/approval` to wrap `tools.Source` and use single lookup in `ExecuteApproved`
- [ ] Update `internal/discovery` to wrap `tools.Source`, add `server` argument, concurrent reads, and `"failed"` reporting
- [ ] Update `internal/connectors/manager` to implement `tools.Source`, read concurrently in `List`, and delete `served`
- [ ] Update `internal/agent`, `cmd/duq`, and `docs/architecture.md` `A-12`
- [ ] Add unit tests for scenarios 1–7 and 10–12

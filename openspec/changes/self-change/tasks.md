## 1. Connector Instructions & ReadOnly Defaults

- [x] 1.1 Write failing unit tests across `internal/connectors/mcp`, `internal/connectors/a2a`, `internal/connectors/manager`, and `internal/discovery` covering `Instructed.Instructions()` (UTF-8 `2048`-byte bound), `Definition.ReadOnly` (`ReadOnlyHint` and `get_task`), `free` default for checked MCP and A2A read-only tools with owner override precedence, and `instructions` output in `tool_search` / `tool_describe`.
- [x] 1.2 Implement `connectors.Instructed`, `Definition.ReadOnly`, `mcp` / `a2a` / `connectorstest` adapters, `manager` checked/A2A read-only default and `tools.Group.Instructions`, `discovery` `instructions` fields, and update `docs/capabilities.md`.
- [x] 1.3 Pass `test/specs`, `golangci-lint`, `go test -race`, `govulncheck`, `openspec validate --all --strict`, `<3m` CI (`diff-cover` + `mutation-diff` + SonarQube Cloud), deploy to production, verify live coordinator flow, and archive `self-change`.

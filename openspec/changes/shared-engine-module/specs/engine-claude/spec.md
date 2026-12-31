## ADDED Requirements

### Requirement: Shared protocol module for Claude and Antigravity adapters

`internal/engine/claude` and `internal/engine/antigravity` SHALL delegate shared wire protocol encoding, ACP error/version/MCP/usage helpers, and stream-json user block serialization to `github.com/duq-ecosystem/engine/claude` and `github.com/duq-ecosystem/engine/antigravity`.

#### Scenario: Pipeline: Claude and Antigravity adapter tests pass using shared engine module

- **WHEN** `go test ./internal/engine/claude/... ./internal/engine/antigravity/...` runs
- **THEN** all replay and contract tests pass with depguard rules permitting `github.com/duq-ecosystem/engine`

## 1. Tests (TDD Red)

- [x] 1.1 Validate `openspec/changes/connector-stream-and-inbox-pagination` with `openspec validate --all --strict`.
- [x] 1.2 Add unit tests in `internal/connectors/manager`, `internal/connectors/a2a`, and `internal/connectors/mcp` covering bounded `"has_more": true` resource page draining, premature non-terminal A2A SSE EOF recovery (`GetTask` terminal capture vs session end for reconnect), and nil-safe/slice-safe MCP subscription middleware.

## 2. Implementation (TDD Green)

- [x] 2.1 Implement bounded `has_more` draining in `internal/connectors/manager/subscriptions.go`, premature EOF stream recovery in `internal/connectors/a2a/stream.go`, and nil/slice guards in `internal/connectors/mcp/stream.go`.
- [x] 2.2 Verify 100% diff coverage, zero `internal/persona/` diff, `openspec validate --all --strict`, `go test -count=1 ./test/specs/...`, `go test -race -count=1 ./internal/connectors/...`, and `golangci-lint run ./internal/connectors/...`.

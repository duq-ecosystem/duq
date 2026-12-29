## 1. Tests (TDD Red)

- [x] 1.1 Validate `openspec/changes/mcp-sse-and-resource-sync` with `openspec validate --all --strict`.
- [x] 1.2 Add unit tests in `internal/connectors/mcp`, `internal/connectors/manager`, and `internal/connectors/a2a` covering `text/event-stream` payloads exceeding `Limits.Body`, dynamic `notifications/resources/list_changed` subscription without session drop, and UTC millisecond `timestamp` stamping on `a2a://tasks/updates` across restarts, and observe them fail.

## 2. Implementation (TDD Green)

- [x] 2.1 Skip `connectors.Bounded` for `text/event-stream` in `internal/connectors/mcp/client.go`, wire `connectors.ResourcesChanged` (`ResourceListChangedHandler` and `ResourcesListChanged` acknowledgement) across `internal/connectors`, `internal/connectors/mcp`, and `internal/connectors/manager`, and stamp missing `Timestamp` in `internal/connectors/a2a/stream.go`.
- [x] 2.2 Verify 100% diff coverage, zero `internal/persona/` diff, `openspec validate --all --strict`, `go test -short -count=1 ./test/specs/...`, `go test -race -count=1 ./internal/connectors/... ./internal/discovery/...`, and `golangci-lint run ./internal/connectors/...`.

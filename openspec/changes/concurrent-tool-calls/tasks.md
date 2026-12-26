## 1. Call-order index propagation and approval ordering (`internal/tools`, `internal/approval`, `internal/agent`)

- [x] 1.1 Add `WithCallIndex` and `CallIndex` to `internal/tools/tools.go` with unit tests in `internal/tools/tools_test.go`
- [x] 1.2 Add `Order` and `HasOrder` to `approval.Pending`, serialize `record` inside `approval.Gate.ForTurn`, and sort `pending` stably by `Order` in `internal/agent/turns.go` with concurrent out-of-order `Card` tests in `internal/approval/approval_test.go` and `internal/agent/approval_test.go`

## 2. Concurrent tool execution across engine adapters (`internal/engine/...`)

- [x] 2.1 Update `engine.Request.Tools` doc and run tool calls concurrently in `internal/engine/native/native.go` while assembling messages and `dialog.Part` slices in call order, with concurrency, ordering, and error-cancellation tests in `internal/engine/native/native_test.go`
- [x] 2.2 Remove `turn` serialization in `internal/engine/mcpbridge/bridge.go`, reserve ordered `calls` slots, guard `st.long` with `longMu` in `parts.go`, and add concurrent ordering and pagination tests in `internal/engine/mcpbridge/bridge_test.go`
- [x] 2.3 Multiplex concurrent tool calls by ID in `internal/engine/remote/server.go` and dispatch concurrent tool calls in `internal/engine/remote/client.go`, with concurrent out-of-order completion and error tests in `internal/engine/remote/remote_test.go`
- [x] 2.4 Update `enginetest.Contract` (`internal/engine/enginetest/suite.go` and `script.go`) and fake runtime players (`internal/engine/claude/contract_test.go` and `internal/engine/antigravity/contract_test.go`) to verify concurrent tool call execution across all engine implementations

## Production verification

- [ ] Verify PR CI finishes under three minutes with all checks, `mutation-diff`, and SonarQube Cloud green, merges to `master`, deploys to production, executes concurrent multi-tool calls in one turn in parallel, and archives `concurrent-tool-calls`

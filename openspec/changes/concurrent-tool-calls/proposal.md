## Why

Every engine adapter (`native`, `mcpbridge` for `claude` and `antigravity`, and `remote` over gRPC) previously serialized multiple tool calls emitted within a single model round, running them one after the other so `approval.Pending` cards and `Reply.Message` tool parts stayed in call order. When a model emits several independent tool calls in one step (such as reading multiple notes, searching connectors, or inspecting nodes), sequential execution multiplies round-trip latency across every tool call instead of overlapping I/O.

## What Changes

- Propagate each tool call's zero-based round index on `context.Context` via `tools.WithCallIndex` and `tools.CallIndex` in `internal/tools`.
- Make `approval.Gate.ForTurn` concurrency-safe with an internal mutex around `record(Pending)`, attach `Order` and `HasOrder` from `tools.CallIndex(ctx)` to `approval.Pending`, and sort recorded `Pending` requests stably by `Order` in `internal/agent` (`turns.answer`) after `engine.Step` completes so confirmation IDs `<seq>-1..<seq>-N` always match model call order even when concurrent `Card` builders finish out of order.
- Update the `engine.Request.Tools` contract and `enginetest.Contract` (`enginetest/suite.go` and `enginetest/script.go`, plus the `claude` and `antigravity` contract players) so multiple tool calls of one step execute concurrently while `Reply.Message` records their call and response parts in call order.
- Run valid tool calls of a round concurrently in `internal/engine/native` (`runToolCalls`) into pre-allocated per-index slots, cancelling sibling calls on the first core error and assembling wire tool messages and `dialog.Part` slices in `0..N-1` order.
- Remove the single-call `turn` channel bottleneck in `internal/engine/mcpbridge`, reserve ordered call slots under `b.mu` before running `st.call` concurrently without holding locks, and guard oversized-output pagination (`st.long`) with `st.longMu`.
- Multiplex concurrent in-flight tool calls by call ID (`map[string]chan *enginev2.ToolResult`) in `internal/engine/remote` (`Server`) and dispatch incoming `ToolCall` stream events concurrently in `Client` with synchronized teardown and first-error stream cancellation.
- Stored state: zero new database tables, migrations, files, or `.env.example` variables; journaled `model.replied` parts and `approval.requested` events keep the exact same schema and deterministic call order.

## Capabilities

### Modified Capabilities
- `engine-native`: Replace single-flight sequential `engine.Request.Tools` execution with concurrent tool call execution per round and deterministic call-order recording of `Reply.Message` parts and `approval.Pending` requests across all engine port implementations.

## Impact

- `internal/tools/tools.go`, `internal/tools/tools_test.go`
- `internal/approval/approval.go`, `internal/approval/approval_test.go`
- `internal/agent/turns.go`, `internal/agent/approval_test.go`
- `internal/engine/engine.go`, `internal/engine/enginetest/suite.go`, `internal/engine/enginetest/script.go`
- `internal/engine/native/native.go`, `internal/engine/native/native_test.go`
- `internal/engine/mcpbridge/bridge.go`, `internal/engine/mcpbridge/parts.go`, `internal/engine/mcpbridge/bridge_test.go`
- `internal/engine/remote/server.go`, `internal/engine/remote/client.go`, `internal/engine/remote/remote_test.go`
- `internal/engine/claude/contract_test.go`, `internal/engine/antigravity/contract_test.go`

## Context

`engine.Request.Tools` previously required every engine implementation to invoke `Provider.Call` strictly one at a time because `approval.Gate.ForTurn` appended `approval.Pending` items to an unsynchronized slice in `turns.answer` and relied on invocation order to assign `<seq>-1`, `<seq>-2`, etc. Enforcing that invariant forced four separate serialization points:
1. `internal/engine/native` looped sequentially over `choice.Delta.ToolCalls`.
2. `internal/engine/mcpbridge` serialized incoming HTTP MCP `tools/call` handlers on a 1-buffered `turn chan struct{}` and appended to `st.parts` and `st.long` without concurrent slot reservation.
3. `internal/engine/remote` (`Server`) held only a single `waiting chan *enginev2.ToolResult`, and `Client` blocked its `Recv()` loop synchronously on each `runToolCall`.
4. `enginetest.Contract` failed any engine whose two `read_note` calls overlapped in flight.

## Decisions

1. **Context-carried call index and ordered approval recording (`internal/tools`, `internal/approval`, `internal/agent`):**
   - `tools.WithCallIndex(ctx, index)` attaches the zero-based call index within a step/round; `tools.CallIndex(ctx)` reads `(index, ok)` without changing the `tools.Provider` method signature.
   - `approval.Gate.ForTurn` wraps `record` in a `sync.Mutex` so concurrent `Consequences: true` calls (including deferred group tools invoked through `discovery`'s `tool_call`, which forwards `ctx` unchanged) never race, and stamps `Order` and `HasOrder` on `approval.Pending`.
   - `turns.answer` also guards `pending` with a mutex and stably sorts `pending` by `Order` after `tr.call` returns, guaranteeing deterministic `<seq>-1..<seq>-N` approval IDs even when tool #0's `Card` resolves slower than tool #1's.

2. **Pre-allocated indexed slots in `native` and `mcpbridge`:**
   - `native.runToolCalls` handles unknown tools and malformed JSON synchronously into `outcomes[i]`, runs valid calls concurrently in goroutines with `tools.WithCallIndex(callCtx, i)`, cancels `callCtx` on any core error from `provider.Call`, waits via `sync.WaitGroup`, and collects `outcomes[0..N-1]` in call order.
   - `mcpbridge.Bridge.call` reserves `slot := len(st.calls); st.calls = append(st.calls, nil)` under `b.mu` on arrival, executes `st.call(tools.WithCallIndex(ctx, slot), ...)` concurrently without holding `b.mu`, stores `st.calls[slot]` under `b.mu` when the step is still active, and flattens `st.calls` in order in `Taken()`. `st.longMu` guards oversized result pagination (`st.long`) in `parts.go`.

3. **Multiplexed bidirectional tool calls in `remote` (`server.go`, `client.go`):**
   - `runStream` replaces the single `waiting` channel with `waiting map[string]chan *enginev2.ToolResult` protected by `r.mu`, registering each in-flight call under its monotonic string ID, deleting it on delivery or `forget(id)`, and rejecting unknown or duplicate result IDs with `codes.InvalidArgument`.
   - `clientStream.receive` dispatches each `RunResponse_ToolCall` to a background goroutine via `toolRunner` carrying sequential `tools.WithCallIndex(stepCtx, idx)` indices, serializing `stream.Send` through `s.mu`, cancelling `stepCtx` and `runCtx` on the first core error via `sync.Once`, and waiting for all tool goroutines before returning.

4. **Cross-adapter concurrency verification (`enginetest.Contract`):**
   - `enginetest.Contract` uses a `testing/synctest` barrier in `notes(2, never)` requiring `peak >= 2` concurrent calls in flight before either returns, while the `claude`, `antigravity`, and `enginetest.Scripted` players dispatch a model call's tools concurrently. Dedicated tests in `native_test.go`, `bridge_test.go`, `remote_test.go`, and `agent/approval_test.go` verify out-of-order completion still yields exact positional ordering.

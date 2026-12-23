# Design: engine-down-told

## Engine Port (`internal/engine`)

- `Request.Waiting func()`: called once, on the goroutine that called `Step`, when the engine has not been in reach for
  the bound of its adapter; the step goes on waiting. Engines without a service never call it.

## Remote Client (`internal/engine/remote`)

1. `NewClient(conn *grpc.ClientConn, downAfter time.Duration) *Client` stores `grpc_health_v1.NewHealthClient(conn)`
   and `downAfter`.
2. Before listing tools or opening `Run`, `Client.waitReady(ctx, req.Waiting)`:
   - Calls `health.Check` with `grpc.WaitForReady(true)` under a timeout of `downAfter`.
   - On success: returns `nil`.
   - If `ctx` ended: returns `ctx.Err()`.
   - On `DeadlineExceeded`: calls `req.Waiting()` once (if non-nil), then calls `health.Check` with `grpc.WaitForReady(true)`
     without a timeout until it answers or `ctx` ends.
3. Opens `service.Run` **without** `grpc.WaitForReady(true)`. If the service drops between health check and stream open,
   `reached(err)` returns `engine.ErrUnreachable` and the runner retries the turn as today.

## Application (`internal/agent`)

- `Parts.EngineDown string` holds the notice text built in `cmd/duq`:
  `My engine <name> has not answered for <n> seconds. I keep waiting, and answer your message as soon as it is back. Until then I answer no command either. If it does not come back, run the install command on the server again.`
- `engine.awaited` (`engineAwaited event[awaitedData]`) sets `turn.awaited = true` on fold.
- `turns.notifyEngineDown(ctx, t)`: if `!t.awaited && tr.engineDown != ""`, sends `tr.engineDown` to the owner in the
  default channel and appends `engine.awaited` (`{}` on success, `{"error": err.Error()}` on send failure).

## Configuration

- `DUQ_ENGINE_DOWN_AFTER=30` in `deploy/.env.example`, `deploy/compose.yaml`, and `cmd/duq/core.go`
  (`environment.Seconds`, required, notEmpty).

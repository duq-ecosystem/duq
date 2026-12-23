# Proposal: engine-down-told

## Why

When the engine's service is down, a turn waits for it indefinitely via `grpc.WaitForReady(true)` inside `remote.Client.run`
without telling the owner anything. Commands stand in the same journal order, so `/engine` waits behind it too.

## What Changes

- Split waiting for the engine's service into its own step in `remote.Client`: check gRPC's standard health service
  (`WaitForReady(true)`) bounded by `DUQ_ENGINE_DOWN_AFTER` seconds; if that bound expires, invoke `req.Waiting` once
  and wait without bound until the service answers or `ctx` ends; then open the `Run` stream without `WaitForReady`.
- Add `Waiting func()` to `engine.Request`.
- In `internal/agent`, pass `Waiting` on answer and compaction calls to send `Parts.EngineDown` once per turn and append
  `engine.awaited` (`{}` or `{"error":"<text>"}`).
- Add `DUQ_ENGINE_DOWN_AFTER=30` (positive seconds, no default in code) to `.env.example`, `compose.yaml`, and `cmd/duq`.

## What Is Stored

- No new table and no new column.
- Event `engine.awaited` in `events` with `{}` or `{"error":"<text>"}` when sending the notice failed.

## What Is Deliberately Absent

- No deadline on the whole step (would cut long answers).
- No failing of the turn on unreachable engine (`turn-waits-for-the-engine` stays).
- No notice on the first refused connection (a container restart or deployment during a turn would send it needlessly).
- No manual loop over gRPC connection state.

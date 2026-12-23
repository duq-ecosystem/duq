## Why

A deployment fails the turn it finds running. `duq deploy` replaces the service `engine` and then the core. The
step the core has on the engine ends with gRPC's `Unavailable`, `remote.Client` returns `engine.ErrUnreachable`
(`internal/engine/remote/client.go`, `reached`), and `turns.step` (`internal/agent/turns.go`) writes it as the
failure of the turn: the owner reads `Turn failed: the engine is not reachable.` for a message nothing was wrong
with.

The root: the stop of a process of Duq is treated in two ways. A core stopped during a turn leaves nothing of the
step in the journal, and the turn is run again from the journal in a new engine session
(`An interrupted turn is run again after a restart`). The service `engine` is a process of Duq as well (P-5), and
its stop is the same event, a step cut by a stop and no failure of the model or of the runtime; yet it had a
requirement of its own, `An engine that cannot be reached is named`, that made it a failed turn.

## What Changes

- A step cut by the stop of the engine's service leaves nothing in the journal, and its turn is taken again from
  the journal in a new engine session: the rule of a stopped core, by the same code.
- A step on an engine's service that does not serve waits until it serves, by gRPC's wait-for-ready. The owner is
  answered when the service is back and is never told `Turn failed: the engine is not reachable.`
- A runtime that fails is told as before: the service that serves answers the step with the failure, and the turn
  fails with its text.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: the requirement `An engine that cannot be reached is named` goes; `A turn waits for the
  engine's service` takes its place.

## Requirements of open changes this change builds on

`runtime-contract`, unarchived on `master`, restates `The client and the server of the remote engine` of
`engine-isolation`, whose sentence about `engine.ErrUnreachable` stays true and is not touched here.

## Impact

Code: `internal/engine/remote/client.go` (the call option), `internal/agent/turns.go` (`step`),
`internal/agent/ledger.go` (`start` holds the rule of a turn taken again, which `load` held for a start alone),
`internal/engine/engine.go` (what `ErrUnreachable` says).

Stored: nothing. A cut step appends nothing; no table and no event is added.

Dependencies: none added, none removed.

Deliberately absent:

- No timer, no pause, no count of attempts and no bound of the wait: a turn waits for the engine's service as it
  waits for a stopped core, and Docker Compose starts both again (`restart: unless-stopped`).
- No word to the owner while the turn waits.
- No second attempt inside the client of the engine: the step is not repeated with the session and the draft of
  the cut one.
- No change of the `native` engine, which runs in the core's process and has no service.

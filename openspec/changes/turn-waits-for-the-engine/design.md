## Context

`turns.advance` runs the first open turn of the ledger; a turn that is started and not finished is given to
`turns.step`. `ledger.load` ended the engine session when the start found such a turn. `remote.Client.Step` opens
the stream `Run` and reads it; `reached` turns gRPC's `Unavailable` into `engine.ErrUnreachable`.

`duq engine` stops its gRPC server at SIGTERM (`cmd/duq/engine.go`, `server.Stop`), which closes the connection
of a running step: the client reads `Unavailable`. Until the new container serves, a new call finds the channel
in `TRANSIENT_FAILURE`, and gRPC fails it with `Unavailable` at once.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `remote.Client.run` | Opens `Run` with the call option `grpc.WaitForReady(true)` | D-1 |
| `turns.step` | A failure that is `engine.ErrUnreachable` is logged and appends nothing; `step` returns nil, and `advance` takes the turn again | D-2 |
| `ledger.start` | A turn that is already started is taken again: it ends the engine session; `ledger.load` no longer does | D-2 |
| `engine.ErrUnreachable` | Its comment: a step cut because the engine went out of reach, to be taken again | D-3 |

gRPC's documentation of the option: the `CallOption` `WaitForReady` of `google.golang.org/grpc`, and
`https://github.com/grpc/grpc/blob/master/doc/wait-for-ready.md`.

## Decisions

- **D-1 The call waits for the channel, by gRPC's wait-for-ready.** With the option an RPC on a channel that is
  connecting or in `TRANSIENT_FAILURE` is not failed: gRPC keeps it until the channel is `READY` or the call's
  context ends. The channel reconnects by gRPC's own connection backoff, which is the library's and not a pause of
  Duq. The core's stop ends the context, and the step returns its error, as every stopped step (`engine.Stopped`).

  *Rejected:* a loop over `ClientConn.WaitForStateChange` before the call: the same wait written by hand, with a
  race between the state read and the call. *Rejected:* a bound of the wait in `deploy/.env.example`: see D-3.

- **D-2 The cut step is taken again from the journal, by the code of a restart.** `step` appends nothing for a
  step that ended with `engine.ErrUnreachable`, so the journal holds what a stopped core leaves: `turn.started`
  and no `turn.finished`. `advance` finds that turn first and calls `step` again, whose call waits by D-1; nothing
  spins, as a step is cut only after a connection was made. What made a turn of a stopped core start a new engine
  session was a line of `ledger.load`; it moves to `ledger.start`, the one place every step passes: a turn that is
  already started is taken again, whoever cut it, and ends the session. `load` holds no rule of a turn any more.

  *Rejected:* a second call inside `remote.Client.Step`: it would repeat the step in the session that may hold
  the message unanswered and write into the draft of the cut step, a second rule beside the one of a restart.

- **D-3 A broken runtime and a stopped service are told apart by who answers, not by time.** A runtime that
  fails (it exits, is signed out, does not answer within `DUQ_ENGINE_TIMEOUT`) is reported by the service that
  serves it, in the `Failure` of the stream, and fails the turn with that text at once. `Unavailable` is gRPC's own
  word that nobody served the call: the service is stopped or being started. A service that never serves leaves
  the turn open, exactly as a core that never starts does; the deployment that left it so has failed at
  `docker compose up --wait`, and Compose restarts the container.

## Risks

- A turn whose step is cut calls its tools without consequences again when it is taken again, as after a restart
  of the core.
- An owner who stops the service `engine` by hand gets no message until it is started.

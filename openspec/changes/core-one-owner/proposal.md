## Why

The life of what the core runs has no single owner in `cmd/duq/core.go`. Its parts are opened in two functions,
`server` and `run`, in two contexts, and closed in four places. Five findings of the audit of 2026-12-22 have this
one origin, and each was checked against `master` as it is now; all five hold:

- **F16.** `server` opens the engine and the sign-ins to the connectors' servers, and only then builds what can
  still refuse: the clients of the MCP servers and of the Registry, the provider of the connectors' tools, the
  discovery, the agent. Its two error returns close the engine alone; the sign-ins are closed by `core`, on success
  only.
- **F155.** The requests of the HTTP server live in the context `core` was given, and the agent in a context `run`
  makes later, `work`. When a part fails, `run` ends `work` and then waits in `Shutdown` for the requests, which
  nothing ended: a health check whose database does not answer holds a core that neither serves nor ends, and
  Compose does not start it again.
- **F156.** The two listeners are opened by a table, a slice and a loop, and read back by index.
- **F24.** The comment of `server` names a parameter the function does not have.
- **F157.** `duq engine` tells its stop by what `Serve` returned. A signal that comes before `Serve` makes it return
  `grpc.ErrServerStopped`, and a clean stop ends with the status 1. On its listener's error path the engine is
  closed in a second place.

Two repairs of the audit are not taken. For F16, closing the sign-ins beside `eng.Close()` in both error returns
is a third list of what to close. For F157, dropping the error "once the context has ended" decides by the moment,
which `send-outcome` removed (its D-5).

## What Changes

- **The checks come first.** The core builds everything that can refuse without the store — its variables, the
  engine's configuration, the channel's adapter, the clients of the MCP servers and of the Registry, the discovery —
  before it opens its database. With the database open it builds the channel from its kept credential and asks the
  platform to accept it, before anything else is opened.
- **One function owns what the core runs.** After those checks one function of `cmd/duq` opens the engine, makes
  the one context of the run, and builds in it the sign-ins, the HTTP server and the link of the nodes; the next
  statement defers the one closing. Every later refusal — of the provider of the connectors' tools, of the agent,
  of an owner who is not paired, of a listener — returns through that closing. No error path names what to close.
- **One context for everything the run starts.** The sign-ins, the requests of the HTTP server, the opening of the
  listeners, the start and the run of the agent live in it. Whatever ends the run ends that context with itself as
  the cause: the signal, a refusal of the start, the end of the HTTP server or of the link, the end of the agent, a
  notice the agent did not take. The first cause is the outcome of the core; the signal is no error.
- **BREAKING** (what the operator observes): a core whose part failed ends, also while a health check waits for a
  database that does not answer; before, it could stay for ever, neither serving nor ending. A core stopped by a
  signal after its context is made ends with the status 0 whatever it was doing; before, a signal during the read
  of the journal ended it with 1 and `context canceled`.
- **The two listeners are two openings.** A failure of the second closes the first.
- **`duq engine` runs in the same form.** It listens, then builds the engine, serves in one context ended with its
  cause, and closes in one place. A signal that comes before it serves ends it with the status 0.
- Removed: the channel `untold` and its `select`; the channels `served` and `agentStopped` and the `select` of four
  cases; the context `work` of `run` beside the context of `core`; the two `errors.Join(err, eng.Close())` of
  `server`; the `defer s.signIns.Close()` and the `errors.Join(..., s.engine.Close())` of `core`; the table, the
  slice and the loop of `listen`; the `context.AfterFunc` of `serveEngine` and the close of the engine on its
  listener's error path.

## Decisions for the lead

None is open. The tech lead decided the fix: the checks before anything is opened, one context for everything
`run` starts, one closing function. Where the spec had to choose within it, `design.md` says what was chosen and
why (D-1, D-3, D-4, D-6).

## The price

- **A check that needs the engine or the sign-ins still comes after them.** The provider of the connectors' tools
  is built from the manager, which is built with the sign-ins; the agent is built with the engine; that the owner
  is paired is asked of the started agent. `internal/connectors` and `internal/agent` are not changed here, so
  these checks cannot come first. They return through the one closing, so nothing stays open after them.
- **F16 has nothing a test can observe.** Sign-ins no wait runs in hold no goroutine and nothing outside the
  process. The finding is repaired by the form of the function, and its scenario shows only what can be seen: the
  status, the line of the error, the closed database, no listener.
- **Only the first cause is told.** An error of the agent or of a server that comes after the run began to end is
  not in the core's error; before, the agent's error was joined to the failure that stopped it. The errors of the
  closing itself — of the HTTP server's shutdown and of the engine's close — are still joined.
- **A stop during the start is told two ways.** A signal before the run's context is made — while the database is
  opened or the platform is asked — ends the core with the error of what it interrupted and the status 1, as today;
  after it, with 0.
- **The order of two refusals changes.** A core with two faults at once reports the earlier check: a client built
  without a transport before a database that cannot be opened, a credential the platform refuses before anything of
  the engine.
- **The test of F157 cannot force the old order.** On the old code the test is red only when `Stop` wins its race
  with `Serve`; it is seen red by repetition (`-count`), and the new form has no race to lose.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: the order of the core's start, the one owner of what the core runs, what ends the core and with
  what status.
- `engine-isolation`: how the service of a vendor's runtime ends on a stop.

## Requirements of open changes this change builds on

`Processes stop on a termination signal` of `foundation` and `The engine is closed after its steps` of
`engine-isolation` are written from `openspec/specs/`: no open change modifies either. The code this change is
written on is `master` with `sign-in-return`, `connector-error-kinds`, `send-outcome` and `commands-apart`
implemented. `connector-error-kinds` (merged, not archived) names the channel `untold` in its design, D-11; its
requirement, `Pipeline: A notice the journal does not take ends the core`, stays as it is and stays green, and this
change's design, D-4, replaces the mechanism.

## What is stored

Nothing. No table, no column, no event, no secret, no variable, no file.

## What is deliberately absent

- A bound in time on the stop: no timeout of `Shutdown`, no second signal, no forced exit. A stop is bounded by an
  event: the end of the one context ends every request, and `Shutdown` returns when the last was answered.
- A check of `ctx.Err()` after a part returned, and a list of the errors that mean a stop (`http.ErrServerClosed`,
  `grpc.ErrServerStopped`). A server that ends after the context ended adds no cause.
- A second place that closes what the core opened, and a guard that closes "if it was opened".
- A change of `internal/connectors`, `internal/channel/telegram`, `internal/agent` or `internal/api`.
- A change of `withStore`: the database keeps its one owner, the function that opens and closes it for the core and
  for every command.
- A restart or a second attempt of a part that failed. A part that fails ends the core, and Compose starts it again.
- A wait for the streams of the nodes at the stop: the link is stopped, as today.
- A new library, goroutine, process, table or variable.

## Impact

Code: `cmd/duq/core.go`, `cmd/duq/engine.go`, and their tests. Configuration: none. Dependencies: none.
Migrations: none. Documents: none; the row of `cmd/duq` in `AGENTS.md` names nothing this change moves.

## Context

**The start today.** `core` reads the configuration (`coreSetup`: the variables, the engine's configuration, the
channel's adapter), then opens the database (`withStore`, which also closes it). Inside, `server` builds the
default channel from its kept credential, opens the engine, makes the sign-ins in the context of `core`, and only
then builds what can still refuse: the clients of the MCP servers and of the Registry, the provider of the
connectors' tools, the discovery, the agent. `run` then asks the platform to accept the channel's credential,
starts the agent and the connectors, opens the two listeners, and serves.

**The contexts today.** The sign-ins and the requests of the HTTP server live in the context of `core`. `run`
makes a second one, `work`, after it built the servers, for the agent alone.

**The end today.** `run` waits in a `select` of four cases: the end of a server (`served`), a notice the agent did
not take (`untold`), the end of the agent (`agentStopped`), the end of the context. Two of them end `work` and wait
for the agent. Then `run` stops the link and calls `Shutdown` with a context nothing ends.

**The closing today.** The engine is closed in three places (two error returns of `server`, the `errors.Join` of
`core`), the sign-ins in a fourth (`defer` in `core`, on success only), the servers in `run`, the first listener in
`listen`.

**`duq engine` today.** `serveEngine` builds the engine, opens the listener (closing the engine when that fails),
registers `server.Stop` on the end of its context with `context.AfterFunc`, and returns what `Serve` returned
joined with the close of the engine.

## Structure

No package, port, table, variable, process or library is added. One goroutine less runs in the core: the agent
runs in the goroutine of the function that owns the run.

| Name | What changes | Decision |
|---|---|---|
| `coreSetup`, `setup` (`core.go`) | Also builds the client of the MCP servers, the client of the Registry and the discovery: what refuses without the store | D-1 |
| `core` (`core.go`) | Reads the setup, opens the store, calls the one owner; closes nothing itself | D-2 |
| the owner of the run (`core.go`) | One function: the checks with the store, the openings, the deferred closing, then the build, the start and the serving | D-1, D-2, D-3 |
| `server` and `run` (`core.go`) | What the owner calls to build and to serve, within the linter's bounds of a function; they open nothing but the listeners and close nothing | D-2, D-3 |
| the type `server` | Its field `untold` goes; it holds the end of the run's context for `notify` | D-4 |
| `notify` (`core.go`) | Ends the run's context with the error of the notice as the cause | D-4 |
| `listen` (`core.go`) | Two openings; a failure of the second closes the first | D-5 |
| `serveEngine` (`engine.go`) | Listens, builds the engine, defers its close, serves in one context ended with its cause | D-6 |
| the outcome of a context (`cmd/duq`) | One function for the core and for `duq engine`: the cause of an ended context, nil when the cause is the stop | D-3 |

`cmd/duq` imports what it imported; `golang.org/x/sync/errgroup` is not taken into it. `internal/connectors`,
`internal/channel/telegram`, `internal/agent`, `internal/api` and `internal/nodes/link` are not changed.

Read for this design, in the sources of the versions `go.mod` names: `context.WithCancelCause` and `context.Cause`
(<https://pkg.go.dev/context#WithCancelCause>: only the first call of the cancel function sets the cause; a call
with nil sets `context.Canceled`; a context ended by its parent has the parent's cause); `http.Server.Shutdown`,
`Serve` and `BaseContext` (<https://pkg.go.dev/net/http#Server.Shutdown>: `Shutdown` closes the listeners, then
waits for the connections to become idle; `Serve` called after it closes its listener and returns
`ErrServerClosed`; a request's context is derived from `BaseContext`); `grpc.Server.Stop` and `Serve`
(<https://pkg.go.dev/google.golang.org/grpc#Server.Stop>: `Stop` closes the listeners and the connections and, with
`WaitForHandlers`, returns after the handlers; `Serve` called after it closes its listener and returns
`ErrServerStopped`).

## Decisions

- **D-1 The order of the start.** Four steps, each refusing before the next opens anything:

  1. Without the store, in `coreSetup`: the variables; the engine's adapter and its configuration; the name and the
     adapter of the default channel; the client of the MCP servers, the client of the Registry and the discovery,
     which `server` builds today after the engine. They need the configuration and the transport alone.
  2. `withStore` opens the database, checks that it answers and applies the migrations, and closes it: unchanged.
  3. With the store, before any other opening: the default channel is built from its kept credential, and the
     platform is asked to accept it (`Check`, which `run` calls today after the engine and the sign-ins were
     opened).
  4. The openings (D-2), then what can refuse only with them: the provider of the connectors' tools (built from
     the manager, which is built with the sign-ins), the agent (built with the engine), `Agent.Start` (the owner is
     paired, the journal is read), `Manager.Start` (the sign-ins a core before it left begun are ended), the two
     listeners.

  The spec had to choose here: "the checks before anything is opened" cannot hold for the checks of step 4 without
  a change of `internal/connectors` and `internal/agent`, which this change does not make. Chosen: every check
  that can come first does, and the rest return through the one closing of D-2, so that their place costs nothing.

- **D-2 One function opens and closes.** After step 3 the owner opens, in this order: the engine; the context of
  the run, made of the context `core` was given with `context.WithCancelCause`; in it the sign-ins
  (`manager.NewSignIns`), and the HTTP server and the server of the link, built and not yet serving. Building the
  two servers opens nothing, and both may be closed without having served. The statement after these openings is
  one `defer`, the closing:

  1. it ends the context with the function's own error as the cause (D-3);
  2. it stops the link's server (`Stop`);
  3. it shuts the HTTP server down (`Shutdown`, in a context that does not end; it returns when the requests, whose
     context ended in 1, were answered);
  4. it waits for the sign-ins under way (`SignIns.Close`; what follows a sign-in that succeeded runs past the
     stop, as today, and the database is still open);
  5. it closes the engine;
  6. it returns the outcome of the context (D-3) joined with the errors of 3 and 5.

  Every return of the owner after the openings passes this closing, whatever was reached: a refusal of the provider
  or of the agent, of `Agent.Start`, of `Manager.Start`, of a listener, or the end of the serving. Before the
  openings a return closes nothing, because nothing is open but the database, which `withStore` closes. The
  linter bounds a function at 60 lines and 40 statements, so the owner calls functions that build and that serve;
  they return an error and close nothing, but for the first listener in D-5.

  The spec had to choose here whether the database joins the one closing. Chosen: no. `withStore` is the one
  function that opens and closes the database for the core and for the commands, and it already has one owner.

- **D-3 One context, ended with its cause; the first cause is the outcome.** Everything the owner starts is given
  the context of D-2: the sign-ins, `Agent.Start`, `Manager.Start`, the opening of the listeners, the base context
  of the HTTP server's requests, `Agent.Run`. The serving is three statements: the HTTP server serves in a
  goroutine that ends the context with what `Serve` returned; the link serves in a goroutine that does the same;
  the agent runs in the owner's own goroutine, and the owner returns what `Run` returned. The closing ends the
  context with that return.

  So whatever ends the run is the cause of the one context: the signal (the cause of the parent,
  `context.Canceled`), a refusal of the start, the end of a server, the end of the agent, a notice not taken
  (D-4). `context.WithCancelCause` keeps the first and ignores the later ones. The outcome is read in one function
  of `cmd/duq`: the cause, and nil when the cause is `context.Canceled` — the stop, told by what the error is, as
  `Agent.Run` tells it (`send-outcome`, D-5). The servers return `http.ErrServerClosed` and `grpc.ErrServerStopped`
  or nil only after the closing stopped them, when the context has a cause already: their returns need no list of
  errors that mean a stop and no look at the moment.

  A part that fails therefore ends the HTTP requests too (F155): their base context is the one the failure ended,
  the health check's ping returns, the request is answered, and `Shutdown` returns.

  The spec had to choose here between this and the form `Agent.Run` has, `errgroup.WithContext` with each part
  wrapped. Chosen: the cause. With a group, `Serve` of the HTTP server returns `ErrServerClosed` on every clean
  stop and would need a wrap that names that error, and a notice not taken has no part to return from. With the
  cause both are one call, and the channels `served`, `agentStopped` and `untold` and the `select` go.

  The spec had to choose what is told when a second error follows the first. Chosen: the first cause alone, as an
  `errgroup` does and as `Agent.Run` does among its parts; the errors of the closing itself are joined. Today the
  agent's error is joined to the failure that stopped it.

- **D-4 A notice not taken ends the context.** `notify`, which the manager calls with the end of a sign-in, calls
  `Agent.Notify`; when that fails it ends the run's context with `notify Duq: <error>` as the cause. The channel
  `untold` of `connector-error-kinds` (its D-11), the `select` with `default` that kept the first error only, and
  the case of `run` that read it go: the first cause is kept by the context. The notices `Manager.Start` gives
  before the core serves take the same path: a refused one ends the context, `Manager.Start` returns the error of
  what it asked next in an ended context, and the outcome is the notice's error, the first cause.

- **D-5 Two listeners, two openings.** The listener of `DUQ_HTTP_ADDR` is opened, then the one of
  `DUQ_NODES_ADDR`; an error is prefixed with the variable of its address, as today, and an error of the second
  closes the first. Once both are open each is given to its server's `Serve` in the next statements, and `Serve`
  closes its listener when it returns, also when the server was stopped before (see the sources read above). The
  table, the slice, the loop and the read by index go.

- **D-6 `duq engine` in the same form.** `serveEngine` reads its configuration and the adapter as today, then opens
  the listener (an error names `DUQ_ENGINE_GRPC_ADDR`, and nothing is open to close), then builds the engine and
  defers its close, then makes its context with `context.WithCancelCause`, serves in a goroutine that ends the
  context with what `Serve` returned, waits for the end of the context, stops the server (`Stop`, which with
  `WaitForHandlers` returns after the step's handler), and returns the outcome of the context by the function of
  D-3. A signal before `Serve` ends the context with `context.Canceled` first; `Serve` then closes its listener and
  returns `ErrServerStopped`, which is no cause. The `context.AfterFunc` and the second close of the engine go.

  The spec had to choose here between this and the repair the verification of the audit names (`ErrServerStopped`
  is the stop by what it is). Chosen: the same form as the core, because it is one rule in one function for both
  programs' servers, and it names no error of a library.

## Alternatives

- **Close the sign-ins beside the engine in both error returns of `server`** (the audit, F16). A third list of what
  to close; the next opening needs a fourth.
- **Give `work` to `s.servers` and leave the rest** (the audit, F155). It ends the requests, and leaves two contexts
  made in two functions, the sign-ins in the outer one, and the `select`.
- **Drop `ErrServerStopped` once the context has ended** (the audit, F157). The decision by the moment.
- **An `errgroup`.** See D-3.
- **Build the agent before the engine is opened.** `agent.New` refuses a nil engine and keeps the one it is given;
  an engine given later is a change of `internal/agent`.

## Risks

- **A request that does not end with its context holds the stop.** `Shutdown` waits for it in a context that does
  not end. The two routes of the core are the health check, whose ping takes the request's context, and the lookup
  of a node, which reads memory. No bound in time is added (see the proposal, what is absent).
- **A stream of a node is cut, not waited for.** `Stop` closes the connections, as today.
- **The outcome of a second failure is not told.** See the proposal, the price.
- **The test of `A service stopped before it serves` is red on the old code only when `Stop` wins the race.** It is
  run with `-count` to be seen red, and is deterministic on the new code.

## Migration Plan

One pull request: the spec, the tests and the code. Nothing is migrated and nothing is configured. A deployment
stops the old core by its old code and starts the new one.

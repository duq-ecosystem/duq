## Context

Each decision removes a cause found by the review of `reviews-2026-12-21` of the process repository and confirmed
against the code. No mechanism is added: no timer, retry, limit, table or flag.

## Decisions

- **D-1 Names.** `catalogue.resolve` names an https address `connectorName(u.Host)`, or, when that name is taken,
  `connectorName(u.Host + "-" + u.Path)`; taken is a shipped name or a kept connector at another address, the rule
  of the registry branch. When the second name is taken too, the connection is answered
  `<name> is connected at another address: <url>.`.
  `taken` returns
  `(bool, error)`; `resolve` returns its error. `Manager.connector` returns, beside the connector, whether it is the
  kept one; `Connect` calls `finish` for a kept one that is not connected and `Add` only for a resolved one.
  `connect`, called with the connector an approved card froze, adds it, and on `connectors.ErrExists` reads the kept
  one: the same URL goes on as now, another URL is answered `<name> is connected at another address: <url>.`. The
  method `kept` is gone. `catalogue.search` is gone; the manager calls the registry's search.
- **D-2 The core's failures.** `Refresh` returns `err` of `definitions` as an error and tells only `failed`. Its
  `nolint` stays for `failed` alone.
- **D-3 The close of a session.** `Client.open` returns the error of `work`; the error of `session.Close` is logged
  at the level error with the host of the server's URL, by a `*slog.Logger` that `mcp.New` takes as its last parameter:
  `ConnectorsConfig.manager` of `cmd/duq/core.go` takes the core's logger as a parameter and gives it to `mcp.New`;
  that parameter, its call and the call of `mcp.New` are the only edits of `cmd/duq`.
- **D-4 Removal.** `drop` calls `vault.forget`, then `store.Remove`.
- **D-5 A forgotten sign-in.** In `Manager.signIn`, after `signedIn` returns, a cancelled `ctx` (the context of the
  sign-in, cancelled only by `forget`) ends the function after `p.give("", "")`: no `tell`, no `drop`.
  `signIn.ended` is renamed `linked` with the opposite result, and both uses follow.
- **D-6 The cut.** The result is cut at the last rune boundary not past the bound: the bound is lowered while
  `!utf8.RuneStart(content[bound])`.
- **D-7 The step's failure.** `failure` moves from `Bridge` into `stepState`. A handler writes it to the step it
  started in. `Bridge.Taken` returns the parts and the failure of the current step and clears the step, in one lock;
  `TakeParts` and the deferred call of it are gone. A handler whose step is no longer current logs its error, by the
  `*slog.Logger` that `mcpbridge.New` takes: the adapter's logger, `engine.Config.Log`.
- **D-8 Standard error.** `process.Start` reads standard error by `bufio.Reader.ReadString('\n')` until `io.EOF`.
- **D-9 Antigravity.** `rt.cause` is applied to the errors of the connection's calls only, not to those of
  `c.reply`. For a nil `rt.proc.Err()` the cause is `the engine exited`.
- **D-10 Native.** `runToolCall` passes `args` to the provider.
- **D-11 Claude.** `prepareTools` returns the path alone. The reasoning of a reply is the one `progress`
  accumulates, which accumulates whether or not a watcher is given; the accumulation in `call` is gone. In
  `onTerminal` the cancel reader is made before the command starts, and every return after the start kills the
  process and waits for it.
- **D-12 Discovery.** `check` returns `(reason string, err error)`: err when the schema does not unmarshal or
  resolve. `call` answers such a tool with `tools.Result{IsError: true}` whose content is
  `the schema of <name> cannot be read: <err>`. The second condition of `check` is gone. `search` reads the
  properties' names by a function that returns none for a schema it cannot read.
- **D-13 The managing tools.** `Provider` builds its managing tools once, in `NewProvider`, with their schemas
  parsed; `parse` returns the arguments alone and `setToolsCard` takes the description from the kept tool.

## Risks

A server whose close fails is no longer told to the owner; the log line of D-3 is where it is seen.

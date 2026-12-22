## Context

A sign-in to an MCP server is one call of the client of the servers, `Servers.SignIn`: the SDK's handler makes the
link, gives it to `fetch`, waits for the authorization `fetch` returns, exchanges the code and lists the tools. The
PKCE verifier lives inside that call. `fetch` holds one request at the hub (`Return.Await`), which calls `ready` once
the hub holds the wait: only then is the link given to the owner.

On `master` the manager kept the sign-ins in a table in memory, wrote the row of a new connector before it asked the
server, and deleted it again when the server failed. The end of a sign-in compared the table to learn whether the
sign-in had been removed, read the context to learn whether the core had stopped, and gave a notice while the core
stopped.

## Decisions

- **D-1 One column.** `connectors.signing_in` says that the link of a sign-in to the connector was given and its
  outcome is not written yet. A boolean: nothing reads a time. The connector's value carries it as
  `Connector.SigningIn`, set by the store alone as `Connected` is.
- **D-2 The store's methods.** `Store.Add` keeps `SigningIn` as it is given, so that a new connector and the beginning
  of its sign-in are one statement. `Add` of a name that is kept changes nothing and is no error: its one caller that
  read `ErrExists`, the connection that wrote before it asked, goes (D-9), and so does `ErrExists`.
  `Store.SetSigningIn(ctx, name, on)` sets it for a kept connector and returns `ErrNotFound` for an absent one; it is
  the store's fifth method (`A-4`). `ToolStore.ReplaceTools` ends the sign-in in the transaction that keeps the tools
  and marks the connector connected. No other method is added.
- **D-3 The write precedes the link.** `Return.Await` takes `ready func() error` and returns the error of `ready` as
  it is. The manager's `ready` keeps that the sign-in began — `Add` with `SigningIn` for a connector that was not
  kept, then `SetSigningIn`, which alone does it for a kept one and for one a connection at the same time kept
  meanwhile — and gives the link only when the write succeeded. The error of the write is the core's: the manager takes it from its
  own `ready`, not from what the client of the servers returned, so it is never told as the server's failure.
- **D-4 One write of the outcome.** A sign-in that connected the server: `ReplaceTools` (D-2). A sign-in again that
  succeeded, and every failure after the link — a refusal, a link nobody used in time, another failure of the
  server, Duq's own failure: `SetSigningIn(name, false)`. The outcome is written, then told.
- **D-5 One rule at the start.** `Manager.Start(ctx)` lists the connectors and, for each with `SigningIn`, calls
  `SetSigningIn(name, false)` and gives the notice of a link that is no longer good. `cmd/duq` calls it once, after
  `agent.Start` (a notice needs the started agent) and before the agent runs. It is the only reader of the column.
  It cannot tell a stop from a kill and does not try.
- **D-6 The stop does nothing.** An exchange whose context ended without success — by the core's stop or by the
  removal of its connector — writes and tells nothing; it answers a request that still waits for its link with
  `<title> did not sign in: its sign-in was stopped`. After a stop the column stays true and D-5 ends the sign-in;
  after a removal the row is gone.
- **D-7 What follows a success runs to its end.** When the exchange returned the tools, the write of the outcome and
  its notice run in `context.WithoutCancel` of the exchange's context, while the exchange is still the one the
  removal of its connector waits for. A stop meanwhile cannot leave a kept grant with a sign-in that says it began,
  and a removal meanwhile deletes the connector after it was connected and told. The notice of every other end is
  given in the same context, as before.
- **D-8 What a sign-in is for is read off the connector.** A connected connector signs in again: its link is asked
  with `again`, its success says `is signed in.` and keeps the tools. A connector that is not connected is being
  connected: its success keeps the tools. The values `signInFor`, `connecting` and `calling` go.
- **D-9 A new connector is written after the answer.** `Manager.connect` reads the connector of the name: when none is
  kept, the resolved one is connected as new. A new connector is written by `Add` at three moments and no other: when
  it waits for a key, at the link (D-3), and when the server answered with its tools, before `ReplaceTools`. `Add`
  of a connector a connection at the same time kept changes nothing (D-2). A new connector whose connection fails was
  never written, and nothing is deleted.
- **D-10 A kept connector whose connection fails is removed.** `The key is kept past the model` and `A sign-in ends
  cleanly` keep it: a connector that waited for a key or for a sign-in, and whose server then fails or cannot be
  signed in to before a link, is removed with its secrets by `Manager.drop`, which is `Remove`'s. Whether the
  connector was kept is known from the read of D-9 and passed down; it is not asked of the store again.
- **D-11 The table in memory holds exchanges.** `SignIns` keeps, by connector, the exchange under way: its stop, its
  end, and the link or the early answer the requests wait for. An exchange leaves the table itself when it has
  written its outcome; `forget` stops one and waits for its end without taking it out. The comparison at the end
  (`end` reporting whether the sign-in was still the one under way) goes: an exchange knows from its own context
  that it was stopped. The bound of the start is the `context.AfterFunc` of the start's context, stopped when the
  link is given; whether a link was given is read off the exchange once it returned, and the question asked of its
  channel (`linked`) goes. The bounds and the exchange are one function, and the end is told where it is kept.
- **D-12 A removal between the read and the exchange.** `SetSigningIn` of a connector removed after it was read
  returns `ErrNotFound`; `begin` answers it through `unlessRemoved`, as every action on one connector does
  (`audit-faults`, D-2).

## Structure

- `internal/connectors`: `Connector.SigningIn`; `Store.SetSigningIn`; `Return.Await` with `ready func() error`. The
  port imports what it imported.
- `internal/connectors/postgres`: the column in the one `SELECT`, in `Add`, in `ReplaceTools`; `SetSigningIn`.
- `internal/connectors/connectorstest`: the store and the return in memory keep the same; the contract suite
  `Contract` gets the cases of `The port connectors.Store` and `The port connectors.ToolStore`.
- `internal/connectors/hub`: `Await` returns the error of `ready`.
- `internal/connectors/manager`: `signin.go` (D-3, D-4, D-6, D-7, D-8, D-11), `manager.go` (`Start`, D-9, D-10).
  It imports what it imported.
- `internal/migrations`: `0005_connectors_signing_in.sql`,
  `ALTER TABLE connectors ADD COLUMN signing_in boolean NOT NULL DEFAULT false`.
- `cmd/duq`: `core.go` keeps the manager beside the sign-ins and calls `Manager.Start` (D-5).

No package, dependency, variable or process is added. Libraries: none new; `context.WithoutCancel` and
`context.AfterFunc` are the standard library's (https://pkg.go.dev/context).

## Alternatives

- **Keep the link in the row and give a second request the link from it.** Refused: the link is good only while its
  exchange is open in this process, which holds it anyway; the row would repeat it, and after a restart hold a dead
  one.
- **Go on with the sign-in after a restart.** Refused: it needs the verifier and the `state` stored and the exchange
  of the code taken out of the SDK's handler (`A-19`).
- **A notice at the stop and the rule at the start.** Refused: two ways to tell one end, and a sign-in told twice
  when the stop's notice was kept and its write was not.
- **Tell first, then write, at the start.** Refused for one order everywhere: the outcome is written, then told. A
  core killed between the two tells nothing of that sign-in either way round at a success.
- **One store method that keeps a new connector with its tools.** Refused: a sixth method of the port for a window
  between two statements that both follow the server's answer; what the window leaves is a connector kept and not
  connected, which the next connection finishes.
- **Drop a failed connection always, kept or not.** Refused: for a new connector it would ask the stores to delete
  what was never written.

## Risks

- [The start gives a notice for a sign-in whose grant was kept and whose outcome was not written, a core killed
  between the two] → the notice says the link is no longer good; the next connection connects with the kept grant.
- [A core killed between the write of an outcome and its notice tells nothing of it] → `/connectors` shows the
  truth; named in the proposal as absent.
- [An installation upgraded while a sign-in is under way] → the old core gives its notice at the stop, the column of
  the new one is false for every row: one notice.

## Migration Plan

The migration adds the column with its default; every kept connector reads as not signing in. No step of the owner.
A rollback to the version before leaves the column unread.

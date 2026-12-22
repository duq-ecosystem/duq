## Context

A sign-in to an MCP server is one call of the client of the servers, `Servers.SignIn`: the SDK's handler makes the
link, gives it to `fetch`, waits for the authorization `fetch` returns, exchanges the code and lists the tools.
`fetch` holds one request at the hub (`Return.Await`), which calls `ready` once the hub holds the wait: only then is
the link given to the owner.

On `master` the manager kept the sign-ins in a table in memory — the link, the early answer, a channel of readiness
and one of the end, joined by a second request — wrote the row of a new connector before it asked the server, and
deleted it again when the server failed. The end of a sign-in compared the table to learn whether the sign-in had
been removed, read the context to learn whether the core had stopped, and gave a notice while the core stopped.

## Can a sign-in survive a restart

No. Between "the link is given" and "the outcome is taken from the hub" the exchange holds:

| What | Where | Can it be kept |
|---|---|---|
| The `state` | `rand.Text()` in `getAuthorizationCode`, `go-sdk@v1.9.1/auth/authorization_code.go:687`; it is in the link | yes, it is read off the link |
| The PKCE verifier | `oauth2.GenerateVerifier()`, a local variable of the same function, `:686`; only its S256 challenge is in the link, `:690`; `AuthorizationArgs` gives the fetcher the URL alone, `:69-72` | no: the handler neither gives it out nor takes one |
| The client, its secret of a dynamic registration, the endpoints, the scopes, the resource | the `oauth2.Config` and `prm.Resource`, local variables of `Authorize`, `:396-410`; `registrations` is not exported, `:189` | no |
| The hub's wait | one held request, `internal/connectors/hub/client.go:52-66` | a new request for the same `state` could be made |

The verifier is what the token endpoint checks the code against (`exchangeAuthorizationCode`, `:740-746`): without
it the code a restarted core would take from the hub cannot be exchanged. Keeping it means leaving the SDK's
`AuthorizationCodeHandler` for a handler of Duq's own — the discovery of the protected resource and of the
authorization server, the registration, PKCE, the exchange, the check of `iss` — which `A-19` and `AGENTS.md` refuse
where a maintained library does it. So a sign-in a restart cut short is ended, and told when the core next starts.

## Decisions

- **D-1 One column, the link.** `connectors.sign_in` is the link of the sign-in under way to the connector, empty
  when there is none; `Connector.SignIn`, set by the store alone as `Connected` is. The link, not a flag: a second
  request is answered from the row, so the memory of the core holds no link.
- **D-2 The store's methods.** `Store.SetSignIn(ctx, name, link)` keeps the link, or, empty, that there is none,
  and returns `ErrNotFound` for an absent connector; it is the store's fifth method (`A-4`).
  `ToolStore.ReplaceTools` empties the link in the transaction that keeps the tools and marks the connector
  connected. `Store.Add` of a name that is kept changes nothing and is no error: its one caller that read
  `ErrExists`, the connection that wrote before it asked, goes (D-8), and so does `ErrExists`.
- **D-3 One straight path.** `begin` → the wait → one write of the outcome.
  - `begin`, one at a time (`SignIns.one`), reads the connector: a row with a link answers with it. Otherwise it
    starts the wait in a context made of the core's and waits for its first answer.
  - In `ready` of `Return.Await` the wait keeps the connector, when it was not kept, and the link (`SetSignIn`), and
    only then answers the request with the link. A store that fails there ends the wait by its own context, and its
    error is the request's.
  - When `Servers.SignIn` returned, the outcome is written once: `ReplaceTools` for a server it connected;
    `SetSignIn(name, "")` for a sign-in again that succeeded and for every failure after the link. Then it is told:
    as a notice when the link was given, to the request otherwise.
- **D-4 One rule at the start.** `Manager.Start(ctx)` lists the connectors and, for each with a link, calls
  `SetSignIn(name, "")` and gives the notice of a link that is no longer good. `cmd/duq` calls it once, after
  `agent.Start` (a notice needs the started agent) and before the agent runs. It cannot tell a stop from a kill and
  does not try.
- **D-5 The stop does nothing.** A wait whose context ended without success — by the core's stop or by the removal
  of its connector — writes and tells nothing; it answers a request that still waits for its link with
  `<title> did not sign in: its sign-in was stopped`. After a stop the link stays in the row and D-4 ends the
  sign-in; after a removal the row is gone.
- **D-6 What ends a wait.** `SignIns.stops` holds, by connector, the function that ends its last wait and returns
  once it ended; `replace` calls it and keeps the next. A removal and a connection of a kept connector that failed
  call it before they delete, which `A removed connector keeps no token` of `connector-hardening` needs: a code that
  comes after the removal finds no wait, and no grant is kept for a connector that is gone. `begin` calls it for a
  wait whose request left before its link. Nothing is taken out of the table: a function that ended its wait does
  nothing. The table of sign-ins with its `join`, `forget` and `end`, the channel of readiness, `sync.Once` and the
  comparison at the end go.
- **D-7 What follows a success runs to its end.** When the exchange returned the tools, the write of the outcome and
  its notice run in `context.WithoutCancel` of the wait's context: `A notice is given past the core's stop` keeps a
  sign-in whose grant was kept from being left under way by a stop at that moment.
- **D-8 A new connector is written after the answer.** `Manager.connect` reads the connector of the name: when none is
  kept, the resolved one is connected as new. A new connector is written by `Add` at three moments and no other: when
  it waits for a key, at the link (D-3), and when the server answered with its tools, before `ReplaceTools`. A new
  connector whose connection fails was never written, and nothing is deleted.
- **D-9 Whether the connector was kept is passed down.** It is known from the read of D-8. A kept connector is not
  added again — one removed meanwhile is answered `not connected` by the `ErrNotFound` of its one write
  (`audit-faults`), not written back — and a kept connector that is not connected and whose connection fails before a
  link is removed with its secrets, as `The key is kept past the model` and `A sign-in ends cleanly` say.
- **D-10 What a sign-in is for is read off the connector.** A connected connector signs in again: its link is asked
  with `again`, its success says `is signed in.` and keeps the tools. The values `signInFor`, `connecting` and
  `calling` go.

## Structure

- `internal/connectors`: `Connector.SignIn`; `Store.SetSignIn`; `ErrExists` goes. The port imports what it imported.
- `internal/connectors/postgres`: the column in the one `SELECT` and in `ReplaceTools`; `SetSignIn`.
- `internal/connectors/connectorstest`: the store in memory keeps the same; the contract suite `Contract` gets the
  case of `The port connectors.Store` and `The port connectors.ToolStore`.
- `internal/connectors/manager`: `signin.go` (D-3, D-5, D-6, D-7, D-10), `manager.go` (`Start`, D-8, D-9). It
  imports what it imported.
- `internal/migrations`: `0005_connectors_sign_in.sql`,
  `ALTER TABLE connectors ADD COLUMN sign_in text NOT NULL DEFAULT ''`.
- `cmd/duq`: `core.go` keeps the manager beside the sign-ins and calls `Manager.Start` (D-4).

No package, dependency, variable or process is added. Libraries: none new; `context.WithoutCancel` and
`context.AfterFunc` are the standard library's (https://pkg.go.dev/context).

## Alternatives

- **A flag in the row, the link in memory.** Refused: a second request needs the link, so the memory would hold the
  table of sign-ins that this change removes.
- **Go on with the sign-in after a restart.** Refused: see above.
- **End a removed connector's sign-in by the store alone** — delete the row, and let the wait find no row when it
  writes. Refused: the SDK keeps the grant (`oauth/<name>`) before the outcome is written, so a code that comes
  after the removal would leave the token of a connector that is gone; `A removed connector keeps no token` forbids
  it. The removal ends the wait first.
- **A notice at the stop and the rule at the start.** Refused: two ways to tell one end.
- **Tell first, then write, at the start.** Refused for one order everywhere: the outcome is written, then told.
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
- [A second sign-in waits while another gives its link, at most `DUQ_CONNECTORS_TIMEOUT`] → one sign-in begins at a
  time so that two requests for one server get one link.
- [An installation upgraded while a sign-in is under way] → the old core gives its notice at the stop, the column of
  the new one is empty for every row: one notice.

## Migration Plan

The migration adds the column with its default; every kept connector reads as without a sign-in. No step of the
owner. A rollback to the version before leaves the column unread.

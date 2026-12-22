## Context

The findings come from a reading of the connectors on `master`; each was opened again on `origin/master` at the
commit this change starts from, and each decision below names the place. `spare-wheels` (the schemas of the tools
built by `jsonschema.For`, no dropped error of a schema) is merged and is not repeated. `structure-connectors` is
merged and not archived: the proposal lists the requirements of its delta this change rewrites.

The executor reads the named place whole before changing it, and stops and reports when the place is not as
described.

## Structure

No package, port, table, secret, variable or library is added. What changes in each package:

| Package | What changes | Decisions |
|---|---|---|
| `internal/connectors` | The comments of `ToolStore.SetState`, `Grants.Renew` and `Servers` say what the delta states; no type, method or error is added or removed | D-3, D-8, D-10 |
| `internal/connectors/manager` | `drop`, the sign-ins (`Close`, the wait of `forget`, one timer in place of `errLate`), the mark of a store's error and its split, the one place of renewal, `catalogue.search`, one pass in place of `compare` and `keepStates`; `unshippable` and `needsKey` are deleted; `New` returns no error | D-1 … D-3, D-5, D-7 … D-9, D-11, D-13 |
| `internal/connectors/mcp` | The headers are set, and a request is made, only for the origin of the server's address; `connection` loses its unreachable branch | D-4, D-12 |
| `internal/connectors/registry` | The type `Limit` is deleted; `New` takes the limit as an `int` | D-10 |
| `internal/connectors/postgres` | `SetState` loses the count of the named tools; no query names `created_at` today, so only the migration changes for the column | D-10, D-14 |
| `internal/connectors/connectorstest` | The contract of the stores follows D-10 and D-15; the suites `ServersContract` and `RegistryContract` are added; the server in memory can renew its grant at a request | D-10, D-15, D-16 |
| `internal/discovery` | `Call` checks a deferred tool called by its own name | D-6 |
| `internal/secrets` | `secrets_test.go` is deleted; no working code changes | D-15 |
| `internal/migrations` | One migration, the next free number, `…_connectors_created_at.sql`: `ALTER TABLE connectors DROP COLUMN created_at;` | D-14 |
| `cmd/duq` | `featured.go` holds the shipped servers as a literal; `featured.json` and `featured_test.go` are deleted; in `core.go` the search limit is `environment.Positive`, `manager.New` returns no error, and the core calls `SignIns.Close` before it closes its database | D-2, D-10, D-11 |

Dependencies stay as `structure-connectors` states them: `manager`, `mcp`, `registry`, `postgres` and
`connectorstest` import `internal/connectors` and not each other; `internal/discovery` imports `internal/tools` and
`internal/toolschema`; `cmd/duq` alone imports the adapters. The strict lists of `.golangci.yaml` do not change:
`cmd/duq` already imports `internal/connectors`, and the manager already imports `time` and `sync`.

Ports: `connectors.ToolStore`, `connectors.Servers`, `connectors.Registry` and `connectors.Grants` keep their
methods; what each promises changes as the delta states. `manager.SignIns` gains `Close`.

Stored: the column `connectors.created_at` is dropped. Nothing else.

Configuration: no variable is added or removed; `DUQ_CONNECTORS_SEARCH_LIMIT` is refused when it is not above
zero, no longer when it is above 100.

Libraries, all already in `go.mod`, each call read in the module cache (`go env GOMODCACHE`):

- `github.com/modelcontextprotocol/go-sdk` v1.9.1. `mcp/sse.go`, `SSEClientTransport.Connect`: the message
  endpoint is `parsedURL.Parse(raw)` of the `endpoint` event, so an absolute address of another origin is taken as
  it is, and every later POST goes there through the `HTTPClient` Duq gives. `internal/util/util.go`,
  `RestrictRedirects`: both transports already follow a redirect only within the origin, so the `endpoint` event
  is the one way to another origin. `mcp/streamable.go`, `streamableClientConn.Write`: an error of the token
  source and of the handler's `Authorize` is wrapped with `%w`; `mcp/transport.go`, `call`:
  `calling %q: %w`; `auth/authorization_code.go`: an error of `NewTokenSource` is wrapped as
  `constructing token source failed: %w`. The chain of an error of `Grants` therefore reaches the caller of the
  client; `call` returns the context's error instead when the context has ended.
- The standard library of Go 1.27 (`go.mod`): `sync.WaitGroup.Go`, `time.AfterFunc`, `context.WithTimeout`,
  `errors.Is`.
- `github.com/pressly/goose/v3` v3.30.2: the migration is a file `-- +goose Up` as the two present ones are.

## Decisions

- **D-1 A dropped connector leaves no sign-in and no grant.** `manager.go`: `finish` drops a connector whose
  tools cannot be read and `drop` does not end the sign-in under way; `Remove` ends it itself. `drop` becomes the
  one place: it calls `SignIns.forget`, which stops the sign-in and waits for its goroutine to end (a `done`
  channel of the sign-in, closed when `signIn` returns), then `vault.forget`, which deletes the two secrets while
  it holds the one place of renewal (D-9), then removes the connector. `Remove` loses its own call of `forget`.
  A sign-in is forgotten by `SignIns.end` before it undoes a failed connection, so `forget` never waits for the
  goroutine that calls it.
- **D-2 The core waits for its sign-ins.** `signin.go`: `begin` starts a goroutine nothing waits for; `core.go`
  closes the database when `core` returns. `NewSignIns` derives a context it can cancel from the core's;
  `begin` starts the sign-in by `sync.WaitGroup.Go`; `SignIns.Close` cancels the context and waits. `cmd/duq`
  defers `Close` after the server is built, so that it runs before the database closes. This is the scenario
  `Pipeline: The core's stop waits for a sign-in under way` of `architecture`, which the code lost.
- **D-3 An error of the store is the core's.** One mark and one split. The mark: `readSecret` and `writeSecret`
  of `vault.go`, the two functions every secret of the manager goes through, wrap an error of the store with
  `errStore` by `%w` (so `errors.Is(err, secrets.ErrNotFound)` still holds for the callers that read it). The
  split: `apart(err)` returns the error as the core's when `errors.Is(err, errStore)`, and as the server's
  failure otherwise. It is called on what `Servers.Tools`, `Servers.Call` and `Servers.SignIn` return: in
  `definitions`, in `call` and in `signedIn`. The port promises that an error of `Grants` stays in the chain, and
  the client of the servers is tested for it. In a sign-in: `signedIn` returns the server's failure apart from
  the core's error; the error of the vault, of the end of the sign-in (`connected`) and of the undoing (`drop`)
  is the core's. `told` gives a core's error to the request that waits (`signIn.err`, returned by `begin`) when
  no link was given, tells the owner `Duq failed while signing in to <title>: <cause>` when one was, and in both
  cases undoes nothing.
- **D-4 The headers stay on the server's origin.** `mcp/client.go`: `headers.RoundTrip` sets the connector's
  headers on every request the session makes. It is given the scheme and the host of the server's address, and
  returns the error `the server sent Duq to another address: <host>` for a request to another origin, before the
  base transport is asked. Recommended over sending the request without the headers: the request would still
  carry the arguments of the owner's call to an address the owner was not shown.
- **D-5 One timer for the start of a sign-in.** `signin.go`: `bounded` builds a context with a cause, a second
  one for the start, an `AfterFunc` on it and a third for the whole sign-in, and `signInEnd` reads the cause
  whether or not the sign-in failed. `bounded` keeps one context, `context.WithTimeout` of the sign-in's time,
  and one `time.AfterFunc` of the start that cancels it when no link was given; it bounds only what is asked of
  the server. `signIn` then runs the end (`connected`, or the text of a sign-in again) in the sign-in's own
  context. `signInEnd` names a failure without a link in a context that has ended as not started in time, and
  with a link as a link no longer good; `errLate` and `context.WithCancelCause` are deleted. A sign-in whose own
  context ended before its link gives the request that waits
  `<title> did not sign in: its sign-in was stopped`.
- **D-6 A deferred tool called by its own name is checked.** `discovery.go`: `Call` passes any name that is not
  one of the three tools to the wrapped provider. It lists the wrapped provider first, as it does for the three
  tools, and gives a name of a deferred tool to `call`, the check `tool_call` uses.
- **D-7 The catalogue asks the registry.** `manager.go`: `Search` calls `m.catalogue.registry.Search`. The lines
  that ask the registry and write the lines of its servers move to `catalogue.search`; `needsKey`, used there
  alone, is written in place.
- **D-8 One pass tells and keeps.** `text.go` `compare` and `manager.go` `keepStates` walk the same two lists by
  the same rule. One function returns the tools to keep, each unchanged one with its kept state, and the names of
  the new, the changed and the gone; `connected` and `Refresh` call it inside `replace`.
- **D-9 One place of renewal, and the renewal keeps its shape.** `vault.go` keeps a map of channels by connector
  that nothing ever empties. It becomes one channel of one place for every connector: `Renew` and `forget` take
  it. A renewal is rare, once in a token's life, and bounded by the time of a call; two connectors whose tokens
  expire together renew one after the other. A channel and not a mutex: a test in the bubble of `synctest` waits
  for a goroutine blocked on it. `Renew` keeps what `renew` returns without comparing it to what was kept.
  Weighed and not taken: one long-lived token source per connector in the client of the servers. It would save
  about thirty lines (`keeping`, the reading of the grant inside the renewal) and would keep the token in memory
  beside the secret `oauth/<name>`: one fact in two places, with an eviction at a removal, at a new sign-in and
  at a refused renewal, and a method of the port `Servers` to evict by. Today a token lives in memory only for
  the session that uses it, and the secret is the one place; that stays.
- **D-10 Checks of what cannot happen are deleted.** `registry.Limit` with `UnmarshalText`: the limit is an
  `int` the core reads as `environment.Positive`; a limit the registry refuses is the registry's failure at a
  search. `SetState` of `postgres.go` and of the store in memory: the count of the named tools against the
  changed rows; the manager has checked the names against the kept tools before it calls `SetState`, and a tool
  a refresh removed meanwhile has no state to set. The row lock of the connector in `SetState` stays: it is what
  keeps a state from falling into a replacement.
- **D-11 The shipped list is code.** `cmd/duq/featured.go` holds the six servers as a literal of
  `[]manager.Featured`, their transport the constant `connectors.StreamableHTTP`; `featured.json`, the embedding,
  the reading and its error are deleted, with the JSON name of `Featured.Description`. `unshippable` and the loop
  of `manager.New` that calls it are deleted, and `New` returns the manager alone: the list is read by the
  reviewer of the literal, and a server of it Duq cannot connect is refused at its connection as any other is.
  The transports' names are then written once, as the constants of `internal/connectors`.
- **D-12 `connection` has two branches.** `mcp/client.go`: the `default` of the switch answers a transport no
  connector has, since the catalogue keeps only the two. `connection` builds the SSE transport for `sse` and the
  streamable HTTP one otherwise; `TestAnUnknownTransportIsAnError` is deleted with the branch.
- **D-13 `New` and the sign-in's functions keep one duty.** `The sign-in of a connector SHALL be bounded by one
  function and told by another` of `architecture` holds after D-3 and D-5: `bounded` bounds, `told` tells.
- **D-14 The column nobody reads is dropped.** `connectors.created_at` is written by its default and read by no
  query. The migration takes the next free number at the time it is written; `core-survives`, in flight, adds one
  too.
- **D-15 Tests that show nothing are deleted or made exact.** `internal/secrets/secrets_test.go` compares five
  constants with their copies. `countedPut` of `signin_test.go` counts the writes of a grant that did not change,
  which D-9 no longer skips. `cmd/duq/featured_test.go` gives the literal to the checks D-11 deletes. The
  contract case `a_state_set_while_the_tools_are_replaced_is_not_lost` passes whenever its goroutine runs after
  the replacement, whatever the store does: it becomes two cases without a goroutine, a state set before a
  replacement that reorders the tools and one set after it, each landing on the tool of that name. The case of
  `SetState` for an absent tool goes with D-10.
- **D-16 One contract for a double and its real client.** `connectorstest.ServersContract` and
  `connectorstest.RegistryContract` run the cases the delta lists against what the caller opens: the double in
  the package's own test, the client of `internal/connectors/mcp` over the SDK's server of its tests, the client
  of `internal/connectors/registry` over a `http.RoundTripper` of the test. Each test the suite now shows
  (`TestAServerThatAnswers401IsUnauthorized`, `TestASignInOverSSEIsRefusedBeforeAnyRequest`,
  `TestGetOfAServerThatIsNotActiveIsAnError` and those of the same subject) is deleted from the client's own
  tests, so that the tests do not grow.

## Estimate of working lines

Lines of working Go without comments and blanks, by decision; the count before and after goes into the pull
request.

| Decision | Added | Removed |
|---|---|---|
| D-1 `drop`, the wait of `forget`, `vault.forget` in the place of renewal | 6 | 1 |
| D-2 `SignIns.Close` and its call | 8 | 0 |
| D-3 the mark, `apart`, the three callers, `told` | 22 | 2 |
| D-4 the origin in `headers` | 6 | 1 |
| D-5 one timer, `errLate` deleted | 3 | 10 |
| D-6 the direct call checked | 4 | 0 |
| D-7 `catalogue.search`, `needsKey` deleted | 3 | 3 |
| D-8 one pass for `compare` and `keepStates` | 20 | 30 |
| D-9 one place of renewal, no comparison | 2 | 11 |
| D-10 `registry.Limit`, the count in `SetState` | 0 | 15 |
| D-11 `unshippable`, the loop and the error of `New`, the reader of `featured.json` | 20 | 41 |
| D-12 the unreachable branch | 0 | 3 |
| Total | 94 | 117 |

Besides Go: 44 lines of `featured.json` are deleted and a migration of 2 lines is added. Tests and doubles:
about 75 lines deleted (D-12, D-15, the tests of `unshippable` and of `Limit`), the suites of D-16 added against
the tests they replace.

## Left as it is, with the reason

- **The JSON names of `connectors.Connector` and `Header`.** A row type of Postgres and a type of the frozen
  arguments of their own would add about twenty-five lines and change nothing the owner or a test observes;
  `structure-connectors` D-2 decided one declared form. With `featured.json` gone the names serve the column
  `headers` and the frozen arguments of `connectors_connect` only.
- **The name of a secret as a type.** It changes the signature of `secrets.Store` and so
  `internal/provision`, `internal/credentials/store` and `internal/nodes/link`, files of other changes in flight.
  It belongs to the change that rewrites the ports.
- **What a content that is not text becomes in a result.** No finding of this change names it.
- **`deploy/.env.example`.** Its comment of the search limit, 1 to 100, stays true as the registry's limit of a
  page.

## Risks

- A tool call that the server answers with 401 between the two statements of a removal — the deletion of the
  secrets and the removal of the row — begins a sign-in for a connector that is then gone; a grant the owner then
  gives would be kept without its connector. Closing it takes a lock of a connector, a mechanism this change does
  not name. D-1 closes the two ways that need no such coincidence.
- One place of renewal for every connector: a token endpoint that stalls holds the renewal of another connector,
  and a removal, for at most `DUQ_CONNECTORS_TIMEOUT`.
- `apart` reads the chain of an error through the SDK. Where the SDK returns the context's error in place of the
  cause, a store's failure in a call whose context has ended is told as the server's; the request that made the
  call has ended by then.
- The migration number may meet that of `core-survives`: the change merged second renumbers its file.

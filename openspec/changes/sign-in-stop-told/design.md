## Context

`internal/connectors/manager/signin.go`: `Manager.signIn` runs a sign-in and tells its end. After the sign-in it
checks its context: when the context ended — `SignIns.forget` of a removal, or the core's stop — it answers a request
that still waits for a link and returns, telling nothing. For a sign-in whose link was given this drops the one fact
the owner needs, at the one moment the core still knows it.

## Decisions

- **D-1** The end of a sign-in by the core's stop is one more end of a sign-in, told where the others are. `bounded`
  gives `signInEnd` whether the context the sign-in runs in ended; `signInEnd` then returns the text of the
  requirement, before its cases of a sign-in's time. The text goes through `told`, which gives a notice in a context
  the stop does not end (`A notice is given past the core's stop`).
- **D-2** `signIn` returns without a notice in two cases only: the sign-in was forgotten, or its context ended before
  it gave a link. `SignIns.end` reports whether the sign-in was under way until that call; `SignIns.forget` takes the
  sign-in out of the table itself, under the lock, before it stops it, so a forgotten sign-in is known as one and is
  never told as stopped by the core. A sign-in that ended well is told by `told` whatever its context is.
- **D-3** A stop that ends the context while the tools of a finished sign-in are kept is the core's error of that
  store and is told as every such error is, `Duq failed while signing in to "<title>": <cause>`; the grant is kept,
  and the next connection of the server goes on with it.
- **D-4** The notice is an `input.received` of the journal, appended while the core stops; the turn that answers it
  runs after the start, as for any input the journal holds without a turn (`The journal is the queue of inputs`). In
  `cmd/duq` the sign-ins are closed, and their goroutines waited for, before the store is closed; nothing changes
  there.
- **D-5** The description of `connectors_connect` gains one sentence (the requirement's). It is a constant text and
  has no unit test; its scenario is verified on production.

## Structure

One package changes, `internal/connectors/manager`: `signin.go` (`SignIns.forget`, `SignIns.end`, `Manager.signIn`,
`Manager.bounded`, `signInEnd`) and `provider.go` (one description). No port, no package, no dependency, no
configuration variable and no stored value is added.

## Alternatives

- **Tell at the start, from the rows.** The core would read the connectors that are kept, not connected and wait for
  no key, and give a notice for each. It covers a killed core. Refused: the row does not say whether a link was
  given, nor whether its end was told already — a connector kept after a link nobody used in time is such a row for
  good — so the owner would be told again at every start, or a mark would have to be stored, which is the second
  place of a fact the spec keeps in memory only.
- **Keep the sign-ins under way in Postgres.** Decided against by `What connector-sign-in stores`: "A sign-in under
  way is not stored".
- **`/connectors` says `not signed in` when no sign-in is under way.** Refused: `waits for a sign-in` is the state of
  the connector, said also after a link nobody used in time (`A sign-in and its wait end in a bounded time`), and it
  stays true after a restart; a second wording would be a second state told of one row.
- **`connectors_refresh` gives a link.** Refused: a refresh reads the tools of a connected server and connects
  nothing; the connection, which the owner confirms, is where a sign-in begins.

## Risks

- [A killed core] → tells nothing; stated in the proposal. The description of D-5 makes the model ask for the link
  that is good instead of repeating one.

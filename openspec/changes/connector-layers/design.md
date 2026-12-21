## Context

`internal/connectors` holds `Store`, `Servers`, `Registry` and their values beside `Manager`, `Provider`, `SignIns`
and `Commands`. Its adapters `postgres`, `mcp` and `registry` import it whole. `SignIns.ServeHTTP` is mounted by
`internal/api`.

## Goals / Non-Goals

Goals: a port package that is only a port (A-2); the HTTP in the HTTP adapter; interfaces within A-4; every rule
written once. Non-goals: any change the owner, the model or the browser observes; a new mechanism.

## Decisions

**D-1. Two packages.** `internal/connectors` keeps `connectors.go` and `ports.go` (the interfaces, `Connector`,
`Tool`, `State`, `Server`, `Definition`, `Entry`, `Header`, `OAuth`, `Authorization`, `Fetch`, `ClientMetadata`, the
errors) and `ClientDocument`, the constructor of a value. Everything else moves, unchanged in behaviour, to
`internal/connectors/manager`: `Manager` (`manager.New`), `Provider` (`manager.NewProvider`), `SignIns`
(`manager.NewSignIns`), `Commands`, the catalogue, the vault, the texts, the names, `featured.json` and its loader.
Import rules: `internal/connectors` allows the standard library and `internal/tools`, as the engine port does: a call
of a server returns `tools.Result`; `internal/connectors/manager` allows the standard
library, `internal/connectors`, `internal/command`, `internal/secrets`, `internal/tools`, and is imported only by
`cmd/duq`. The tests move with their code.

**D-2. The callback.** `internal/api` declares `SignIns interface { Authorize(state string, a connectors.Authorization)
bool; Refuse(state, code string) (bool, error) }`; `Public` takes it. `public.go` reads the query, replaces an error
code outside RFC 6749 §4.1.2.1 by `invalid_request`, calls one of the two methods and writes the three plain-text
pages with the headers they have today. Each method takes the sign-in of the state, once, and reports whether the
state was known; `Refuse` returns the error the sign-in ends with, whose text the page shows. `manager.SignIns` has
no `ServeHTTP` and imports no `net/http`. `internal/api` imports `internal/connectors`, not the manager.

**D-3. Two stores.** `connectors.Store` holds `Add`, `Get`, `List`, `Remove`; `connectors.ToolStore` holds `SetTools`,
`Tools`, `SetState`. The adapter of Postgres and the store in memory implement both; the contract suite takes a value
of both; `manager.New` takes both. The `nolint:interfacebloat` is removed.

**D-4. `Grants`.** The port declares
`Grants interface { Keep(ctx, grant json.RawMessage) error; Renew(ctx, renew func(kept json.RawMessage) (json.RawMessage, error)) error }`.
`Renew` gives `renew` the grant kept last and keeps what it returns when it differs, one renewal of a server at a
time. `OAuth` is `{Client ClientMetadata; Grant json.RawMessage; Grants Grants}`. The vault implements it and holds
the lock; `mcp` calls `Renew` and inside it returns the kept grant when its token is valid, or the renewed one. A session's
token source guards its own token with a mutex of its own, so a valid token is given without a read of the store. The
port imports no `sync`. The scenario `Pipeline: A kept sign-in keeps its form` stays green.

**D-5. Written once.** `connectors.StreamableHTTP` and `connectors.SSE` name the transports; `mcp`, `registry` and
the manager use them. `Manager.named(ctx, connector, tools)` returns the kept tools of the connector and the names chosen, those named or all of them, from one read of the store; `SetTools`
and the card of `connectors_set_tools` call it. `asked(headers []Header) []Header` returns the required headers the
owner must fill; `needsKey`, the card of `connectors_connect` and the vault call it.

**D-6. A thin provider.** `Manager.Tools(ctx)` returns every kept tool with its connector, and
`Manager.Call(ctx, name, arguments)` calls the tool of a connected server and maps a server's failure, as
`Provider.each` and `Provider.serverCall` do today. `Provider` calls methods of `Manager` only and reads none of its
fields. A name that is no tool answers `tools.UnknownTool(name)`, an error result, not an error.

**D-7.** `Featured` of the manager and `ErrKeyForm` of `internal/secrets/postgres` become unexported.

## Risks / Trade-offs

A large move of files → no behaviour changes in the move; the moved tests run as they are, and the commits that move
are apart from the commits that change.

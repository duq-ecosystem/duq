## Why

Rules of the connectors live in their driven adapters, and the ports carry traces of one adapter. The store of
Postgres and the store in memory each merge the states of a server's tools; the registry client decides which
servers Duq connects; the application cuts `state` out of the link the SDK built; `ErrTooLarge` is half a sentence
its adapter completes; the two public routes are written in the port's package and again in `internal/api`; the
store of Postgres binds its columns to the order of a port struct's fields.

## What Changes

- The manager computes the states of a refreshed server's tools; a store writes the rows it is given.
- The registry client returns what the registry holds; the catalogue decides what Duq connects.
- The port of a sign-in gives the `state` with the link.
- `ErrTooLarge` is a whole sentence; its adapter wraps it with the bound.
- The public routes have one source.
- The store of Postgres reads its rows by column name.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: a rule of the connectors is written once, in the application.

## Impact

Code: `internal/connectors`, `internal/connectors/manager`, `internal/connectors/postgres`,
`internal/connectors/connectorstest`, `internal/connectors/registry`, `internal/connectors/mcp`, `internal/api`.
Stored: nothing new; no table and no column changes. Dependencies: none. Absent on purpose: result values in place
of the manager's texts — the owner and the model are told the same sentences, which the specs fix, and a second
form of them would add a type and a formatter per outcome with no second presentation to serve.

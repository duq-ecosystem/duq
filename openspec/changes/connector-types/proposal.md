## Why

`connectors.Manager` is one type with three reasons to change. It holds the owner's actions (search, connect, key,
tools, refresh, remove, list); it knows where a server is found (the shipped list and the registry, and the name a
registry entry gets); and it knows what Duq keeps of a server in the store of secrets and how a server is reached
with it (the keys of its headers, its OAuth grant, the renewal of its token under one mutex per connector). Its
fields show it: the registry client and the shipped list are used by the search and the resolution alone, the store
of secrets and the mutexes by the access alone. `structure-remainder` split the file by role; the type stayed one.

## What Changes

- `catalogue`, a type of `internal/connectors`: the shipped list and the registry; it searches and resolves a
  server and knows nothing of the store of connectors or of secrets.
- `vault`, a type of `internal/connectors`: what Duq keeps of a server in the store of secrets and the
  `mcp.Server` a connector is reached by, with the mutex its token is renewed under.
- `Manager` keeps the owner's actions and holds a `catalogue` and a `vault`; it loses the fields `registry`,
  `featured`, `secrets`, `mu` and `renewals` and every direct call of the registry client and of the store of
  secrets.
- No behaviour, text, variable, table or dependency changes. Both types are unexported: nothing outside the
  package changes, `NewManager` keeps its parameters.

Stored: nothing new.

Deliberately absent:

- No interface over `catalogue` or `vault`: each has one implementation and one user; an interface would be a
  mechanism without a second case.
- `Provider` and the sign-in stay as they are, but reach a server through the manager's `vault`.
- The texts told to the owner stay in the actions; `client-interface` owns them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: gains the requirement that the connectors' manager holds the owner's actions only.

## Impact

`internal/connectors` (`manager.go`, `access.go` becomes `vault.go`, new `catalogue.go`, `provider.go`,
`signin.go`, `command.go`, their tests), `AGENTS.md`.

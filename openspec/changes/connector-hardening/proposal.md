## Why

The project owner asked for the tools by which Duq finds, connects and calls MCP servers to be debugged and
searched for holes. A review of the code of `master`, each path read end to end, found no way past the owner's
approval and no leak of a key, and found the defects below. Each is fixed where it originates.

1. A server's answer the store cannot keep (a NUL character in a tool's name or description) is returned as an
   error of the core on the command path; the core stops, and after its restart Telegram hands the same command
   again: a restart loop a server causes.
2. A registry entry's address is taken unchecked, and the SSE transport posts wherever the server's `endpoint`
   event says, with the owner's key in the headers.
3. An address given by hand is checked only for `https://`; the core connects to private and loopback addresses,
   and the transport Duq gives the SDK switches off the SDK's own guard of the OAuth discovery.
4. Nothing a server sends is bounded: the number of tools, a description, a schema, a call's result, a response.
5. The card of `connectors_connect` shows only the name the model gave. The address is resolved after the approval,
   and a registry server named `…/github` is kept as `github`, the name of a shipped server.
6. The card of a server's tool shows the server's own description, unbounded, above the arguments.
7. A connector command waits inside the loop that takes Telegram's updates, up to the sign-in's ten minutes; the
   registry has no time bound at all.
8. Removing a connector does not end its sign-in under way; the sign-in then keeps a token for a removed name.
9. A tool's state is written by its position after a separate read; a refresh in between moves it to another tool.
10. `connectors_set_tools` without tools means "all" when it runs, not when its card was shown.
11. Any failure of the token endpoint is told as a sign-in that ended; two renewals at once lose the token.
12. The `error` of the sign-in's callback is sent to the owner as it came.
13. A header with two placeholders is filled with one key and sent with the other placeholder as it is.
14. An address with a key in its query is kept unsealed and shown to the model.

## What Changes

- A server's answer never stops the core: what cannot be kept is left out and named.
- Every address the core calls for a connector — given by hand, taken from the registry, named by a server's
  `endpoint` event or by its OAuth metadata — is `https`, has no user information and no query, and resolves to a
  public address; the check is made where the connection is dialled.
- Bounds, each a variable: tools per server, the size of a description and of a schema, of all the kept
  definitions of a server, of a call's result, of a response.
- The card of a connection shows the resolved title, address, transport and asked headers; the card of a server's
  tool shows the connector, the tool and the arguments, and the description only as its first line, bounded.
- A registry server is never kept under the name of a shipped one.
- A server that is not of the list shipped with Duq is told as not checked by Duq, in the search and on the card.
- The phase of a connection before its sign-in link is bounded by `DUQ_CONNECTORS_TIMEOUT`, and so is the registry.
- The other defects of the list are fixed as the design says.

## What is stored

No new table. The column `connectors.id text NOT NULL UNIQUE`, added by the SQL migration `0005_connector_id.sql`,
is the identity of a kept connector: 16 random bytes from `crypto/rand` in hex, given once when it is kept. It
exists because a name is taken again by a connector kept after its removal: what outlives one read of a connector
(a session, a renewal, a sign-in, an approved call) and the secrets `connector/<id>` and `oauth/<id>` are bound to
the ID, so none of them reaches the connector kept later under the name. A row kept by an earlier version is given
`id = name`, the name its secrets are kept under. `connector_tools` is written by the tool's name instead of its position. The column type
of `events.data` changes to `json`. The goose Go migration `0004_connector_tools_schema.go`, given to the
provider by `goose.WithGoMigrations`, deletes the rows of `connector_tools`, kept by earlier versions, whose
`input_schema` the rule of `tools.ValidateSchema` as of this migration refuses, applied by the migration's own copy
of the rule, frozen with it, and no copy of it in SQL: no engine takes them; a refresh of their connector reads them
again by the rule of today.

## What is deliberately absent

- A scan of a server's texts for hostile wording: no list of patterns separates an honest description from a
  hostile one; the owner's card and the states of the tools are the control.
- A list of allowed servers: the owner connects any server.

## Capabilities

### New Capabilities

- `connector-hardening`: what a connected server, a registry entry and a text the model read cannot do.

### Modified Capabilities

- `external-connectors`: the requirement "Duq lists, refreshes and removes what is connected" narrows "a changed
  tool asks": a tool the owner turned `off` stays `off`, changed, gone or returned, so a refresh does not undo the
  owner's word. The
  requirements of `connector-sign-in` stay as they are.

## Impact

- `internal/connectors` (`manager.go`, `provider.go`, `signin.go`, `name.go`), `internal/connectors/mcp`,
  `internal/connectors/registry`, `internal/connectors/postgres`, `internal/connectors/connectorstest`,
  `internal/approval`, `internal/agent`, `cmd/duq` (`outside.go`), `deploy/.env.example`, `test/integration`.
- `docs/architecture.md`, `AGENTS.md`.
- `internal/tools`, `internal/engine/mcpbridge`, `internal/migrations` (`0004_connector_tools_schema.go`).

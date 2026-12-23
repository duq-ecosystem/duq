## Why

Duq kept in Postgres a copy of what belongs to somebody else: the definitions of a server's tools (name,
description, input schema), in `connector_tools`. The standard (MCP, revision 2026-07-28) and the two projects Duq
was compared with treat the list of a server's tools as the server's answer: read whole, held while it is good,
dropped when the server says it changed.

Everything below grew from the copy, and none of it bounded what it was said to bound:

- `DUQ_CONNECTORS_TOOLS_LIMIT`, 200 tools of a server: it was applied after the whole list was read into memory, it
  kept the first tools in the server's order and not the ones the owner needs, and it answered a server that does
  not fit with a cut list, which Duq's own rule forbids (no degraded mode).
- The part of `DUQ_CONNECTORS_TEXT_LIMIT` that dropped a tool for a long description or schema.
- The manual refresh, `connectors_refresh` and `/connectors refresh`: the only way the copy followed the server.
- The line `Left out:`, the choice of the tools kept, the comparison of a kept definition with a new one.

The owner's decision of 23.12: the copy leaves Postgres. Postgres keeps what is Duq's own: the server, its secrets,
and the owner's decisions about its tools.

## What Changes

- **The list of a server's tools lives in memory.** It is read from the server whole, every page, by the one call
  that existed, and held by the connectors' manager for the connector it was read for. It is held until the server
  says the list changed, the connector is removed or the core stops. A list that is not held is read when the tools
  of the connector are next asked for: by a step of a turn, by `/connectors` and `connectors_list`, by
  `connectors_set_tools`, by a connection of the server. After a start nothing is held, so the first of those reads
  it anew.
- **The server's `notifications/tools/list_changed` drops the held list.** For a server that speaks the revision
  2026-07-28 and declares `tools.listChanged`, the MCP Go SDK opens the stream `subscriptions/listen` in the session
  that read the list, and that session stays open; the notification marks the list as changed, and the next reader
  closes the session and reads the list again.
- **Postgres keeps the owner's decisions and nothing of the server's.** `connector_tools` is `(connector, name,
  state)`: a row is a decision of the owner about the tool of that name. A tool the server lists that has no
  decision asks the owner, as every tool of a new server did. A decision about a tool the server lists no more
  stays, and applies when the server lists that name again; it goes with its connector.
- **The existing connections are not kept** (the owner's ruling of 23.12). One SQL migration drops `connectors` and
  `connector_tools`, creates them anew in their new form and deletes the secrets of the connectors (`connector/*`
  and `oauth/*`), so none is left without its connector. No row is moved. The owner connects the servers again.
  No other table and no other secret is touched.
- **Gone:** `DUQ_CONNECTORS_TOOLS_LIMIT`; the bound of a tool's description and schema; `connectors_refresh`,
  `/connectors refresh` and the reserved connector name `refresh`; the line `Left out:`; the return of a tool to
  `asks` when its definition changed; the port `connectors.ToolStore` (in its place the port `connectors.Decisions`,
  `SetConnected` and `SetState`, beside `connectors.Store`, which has the five methods a port may have); the type `connectors.Tool`; the columns `position`, `description` and `input_schema`.
- **`DUQ_CONNECTORS_TEXT_LIMIT` keeps its name and its other use**: the bytes of the text of the end of a sign-in.
  It is not renamed: one variable less in an installation's `.env` to change, and the name says what it bounds, a
  text.
- **A server that fails its listing has no tools until it answers.** Its tools are not offered to the model;
  `/connectors` says `did not answer: <cause>` on its line; it is asked again at the next reading, which is the
  next use. Connecting a connected server reads its list by the same path: it answers that the server is already
  connected, or that it did not answer, or, for a server that answers 401, gives the sign-in link, as a call of its
  tool does.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: where the tools of a server come from, what is stored, the ports, the managing tools and
  the commands without the refresh, the texts of a connection and of the list.
- `connector-hardening`: what bounds a server's answer; the configuration without the two bounds of the copy.
- `tool-discovery`: the text of a connection without `Left out:`; what a description is read from.
- `connector-sign-in`: the notice of a connection without `Left out:`; a server that answers 401 to a listing.
- `foundation`: the bounds the core reads.
- `architecture`: the rule of the connectors written once.

## Requirements of open changes this change builds on

Requirements this change modifies were last written by changes that are merged and not yet archived. Each is taken
here as that change left it:

- `The port connectors.Store` and `What external-connectors stores`, as `connector-identified` and `signin-kept`
  wrote them; `The port connectors.Servers`, as `tool-resolved-once` wrote it; `The same actions are commands of
  the core, kept as inputs`, as `commands-are-inputs` renamed and wrote it; `A failure is told as what it is` and
  `The list tells what every connector waits for`, as `connector-error-kinds` wrote them; `What a server sends is
  bounded`, as `outside-bound-one-rule` wrote it; `The core reads the bounds it gives the application`, as
  `context-fits-request` wrote it.
- `A refresh reads the server of a connected connector only`, which `refresh-of-connected` added, and the
  modification of `Duq lists, refreshes and removes what is connected` of the same change, are withdrawn by this
  one: there is no refresh.

This change is archived after all of them.

## Impact

Code: `internal/connectors` (the ports), `internal/connectors/manager`, `internal/connectors/mcp`,
`internal/connectors/postgres`, `internal/connectors/connectorstest`, `internal/migrations`, `cmd/duq` (the
configuration and the wiring), `deploy/.env.example`, `deploy/compose.yaml`, `AGENTS.md`, `test/integration`.
`internal/discovery` does not change: it searches what the provider lists, which is now the server's list.

Stored, each table with the reason it exists:

- `connectors`: the server the owner connected (name, title, address, transport, declared headers), whether its
  connection was finished, the link of a sign-in under way, and its identity. It exists because a connection
  survives a restart. Unchanged in what it holds.
- `connector_tools`: `(connector, name, state)`, the owner's decision about the tool `name` of the connector of the
  identity `connector`. It exists because a decision of the owner survives a restart. It references the connector's
  identity, so a decision goes with its connector and never reaches one kept later under the same name.
- The secrets `connector/<id>` and `oauth/<id>`, unchanged.

Not stored, and not state that survives a restart: the list of a server's tools. It is the server's, read from it,
and what a restart loses is read again.

The journal: an approval that waits, and a call of `/key`, name a tool or a connector that the migration removed.
Both are answered by the rules that exist: an approved call of a tool the provider does not offer is the result
`unknown tool "<name>"`, and `/key` for a connector that is not kept answers that none is connected. The start of
the core reads nothing of the connectors from the journal.

Dependencies: none added, none removed.

Deliberately absent:

- **No comparison of a tool's definition with an earlier one** (the owner's ruling of 23.12). A decision is by the
  tool's name alone: a tool set `free` stays `free` whatever the server says of it later. No hash, fingerprint or
  copy of a description or a schema is kept anywhere, nothing is told as `new`, `changed` or `gone`, and no tool
  returns to `asks` by itself.
- No bound on the number of a server's tools, of its pages, or of the bytes of a description or a schema. A hostile
  server is bounded by what exists: the time of the listing, `DUQ_CONNECTORS_TIMEOUT`, and the bytes of one
  response, `DUQ_CONNECTORS_BODY_LIMIT`. A listing past either fails whole.
- No reading of a list on a timer, by the response's `ttlMs`, at the failure of a call or at the core's start; no
  retry and no pause after a failed listing; no memory of a failure.
- No notification from a server of a revision before 2026-07-28. The SDK hears it there on a `GET` stream it opens
  inside `Connect`, on a context of its own that the time of the listing does not bound. The list of such a server
  is read again after a start of the core only.
- No notice of the end of the stream `subscriptions/listen`: the SDK reports it to nobody. A list whose stream
  ended is held until the core starts again.
- No word to the owner when a list changed, and none naming a tool Duq does not offer.
- No change of what makes a tool one Duq does not offer: a name for the model longer than 64 characters or equal
  to an earlier one's, a name the store cannot keep, an input schema Duq cannot read. Such a tool is still dropped;
  it is no longer named.
- No carrying over of the connections of an installation, and no change of any other table.

# Proposal: servers-asked-when-used

## Why

Today, building the tool list for every model step (`Manager.served`) asks every connected MCP server whose tool list is
not yet held in memory, sequentially, before the model is even called. A server that is slow or down holds up every
unrelated turn by up to `DUQ_CONNECTORS_TIMEOUT`. Furthermore:

- `toolschema.Check` accepts JSON Schema boolean schemas (`true`), whereas `discovery.fields` only unmarshals JSON
  objects, so a server tool with schema `true` passes `choose` and later fails every `tool_search`.
- `Session.Changed()` returns a never-closing channel for servers whose `listChanged` notifications cannot be heard
  (servers without `tools.listChanged`, or streamable HTTP servers speaking a revision older than `2026-07-28`), so
  their tool list is cached forever until restart.

## What Changes

1. **Single schema reader (`internal/toolschema`)**: add `toolschema.Read(schema)` accepting only a JSON object that
   resolves as a JSON Schema, used by both `manager.choose` and `discovery.search`; delete `discovery.fields`.
2. **Honest `Changed()` on `connectors.Session`**: return `nil` when list changes cannot be heard (no
   `tools.listChanged`, or streamable HTTP older than `2026-07-28`); re-read the list on each read for such servers
   while keeping the last read list in memory for name lookups.
3. **Lazy tool groups (`internal/tools`, `internal/approval`, `internal/discovery`, `internal/connectors/manager`)**:
   - Introduce `tools.Group` and `tools.Source` (`List` and `Groups`), delete `Tool.Deferred` and `Tool.Group`, and
     centralize group-name splitting and single-group lookup in `internal/tools`.
   - `internal/approval` wraps `tools.Source` and returns `tools.Source`; `ExecuteApproved` uses the single lookup.
   - `internal/discovery` wraps `tools.Source` and returns `tools.Provider`: `List` asks no server; `tool_search`
     lists held tools or `not read yet, a search reads it`, accepts optional `server`, reads groups side-by-side, and
     reports failed servers in `"failed"`.
   - `connectors_list` and `/connectors` read server lists side-by-side; `Manager.served` is deleted.

## What Is Stored

- No new table, no new column, and no new secret. Held sessions and last-read tool lists remain in process memory.

## What Is Deliberately Absent

- No shorter timeout, no cache of failed servers with expiry, no eager listing at core start, and no reading of
  servers during step setup.

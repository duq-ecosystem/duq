## Why

When multiple OAuth accounts (for example, the owner's personal Google account and Duq's own Google account) are connected on pre-registered OAuth connectors, an isolated or cold session (cron trigger, forum topic, compacted turn, or post-restart turn) has no conversation memory of connecting them. Previously, `tool_search` listed only `<server>: <n> tools` (or `not read yet`) with empty group `instructions` when the remote MCP server returned none, so a model calling `tool_search` and `tool_call` without `tool_describe` or `connectors_list` never saw the connected accounts. Managing tool descriptions (`connectors_list`, `connectors_connect`, `connectors_remove`) also omitted connected OAuth accounts, `add_account`, and per-account `account` disconnect from their top-level descriptions.

## What Changes

- Add optional `Note string` on `tools.Group` and render ` [<note>]` at the end of a group's `Servers:` line in `tool_search` (for unread, full, and count-collapsed lines) when `Note` is non-empty.
- Populate `Group.Note` (`accounts: <email> (default), ...`) and `Group.Instructions` (`Connected accounts: ... Pass optional "account" in tool arguments to choose which account a tool runs as.`, combined with any upstream MCP server instructions) for connected OAuth provider connectors from sealed `secrets` at `Groups(ctx)` time (zero network calls, survives restarts).
- State connected OAuth accounts, `add_account`, and per-account `account` disconnect explicitly in the descriptions of `connectors_list`, `connectors_connect`, and `connectors_remove`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tool-discovery`: Render optional `tools.Group.Note` on server lines in the `tool_search` description.
- `google-workspace`: Surface connected OAuth provider accounts in `tool_search` server notes, group `instructions` (for `tool_search` and `tool_describe`), and managing tool descriptions so fresh sessions discover all accounts without conversation memory.

## Impact

- `internal/tools/tools.go`
- `internal/discovery/discovery.go`, `internal/discovery/discovery_test.go`
- `internal/connectors/manager/provider.go`, `internal/connectors/manager/text.go`, `internal/connectors/manager/accounts_test.go`
- `cmd/duq/google_workspace_test.go`

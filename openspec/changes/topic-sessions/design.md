# Design: topic-sessions

## Context
`DUQ-6` and `telego-group-context` introduced per-room `threads` in `internal/agent` and `telego` `GetChat`/topic metadata in `internal/channel/telegram`, but `internal/agent` still split `"/topic/"` strings directly, private bot DM topics collapsed into `"main"`, pending approvals were closed across sessions, and `triggers.Trigger` could only fire into the owner's flat default DM (`"main"`).

## Decisions
1. **Opaque `Address` + `ParentAddress` across ports**:
   - `internal/channel/telegram` sets `Address: "<chat_id>/topic/<thread_id>"` and `ParentAddress: "<chat_id>"` whenever `isTopic && threadID > 0` (in both forum groups and private bot DM topics) and caches topic titles from `ForumTopicCreated`/`ForumTopicEdited` for both.
   - `identity.ChatPolicy` stores `ParentAddress` (`chat_policies.parent_address`), allowing `internal/agent` to delete all `"/topic/"` string parsing (`topicAddressSeparator`, `baseGroupAddress`, `baseGroupTitle`).
2. **1 Place = 1 Persistent Session + Session-Scoped Approvals**:
   - Flat owner DM and voice nodes use `"main"`; owner private bot DM topics (`ChatKind == "private"`, `ParentAddress != ""`) use `"topic:<channel>:<address>"`; groups and group topics use `"group:<channel>:<address>"`; allowed non-owner DMs use `"dm:<channel>:<sender>"`.
   - `openApproval` records the requesting turn's `(session, channel, address)` so `closeUnanswered` only closes approvals in the same session and `ApprovalPress` resumes the requesting session.
3. **Direct In-Session Trigger Execution & Group Trigger Tool Contour**:
   - `triggers.Trigger` adds `Channel` and `Address`. `runner.Config.ResolveTarget` defaults omitted targets on `trigger_create` to the active turn's non-default owner topic (or `("", "")` in `"main"`) and resolves explicit targets via `resolveAllowedTarget` (exact address, human title, or `"main"` reset).
   - `Agent.Trigger` routes a targeted trigger directly into `"topic:<ch>:<addr>"`, `"group:<ch>:<addr>"`, or `"dm:<ch>:<sender>"` (or `"main"` when unset), relying on existing `th.silent` `keepTurns` hygiene for `NO_REPLY` and per-session `context.compacted`.
   - Owner sessions (`"main"`, `"topic:*"`) keep full owner tools (`Parts.Gate` / `Parts.Tools`); participant messages in `"group:*"` / `"dm:*"` keep `ChatTools`; `kindTrigger` inside `"group:*"` receives `Parts.ExternalGate` (`provider` MCP connectors + `ChatTools` wrapped in `Parts.Tools`), physically omitting host/admin/private-DM tools (`bash`, `nodes`, `browser_*`/`screen_*`/`ui_task`, `journal`, `manage_chats`, `trigger_*`, `telemetry`).

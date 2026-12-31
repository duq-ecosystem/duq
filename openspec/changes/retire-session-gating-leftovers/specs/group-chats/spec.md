## MODIFIED Requirements

### Requirement: Hard non-main tool and context quarantine
Tool permissions SHALL be gated by user rather than session: owner turns (`isOwnerSession`, `ByOwner`, `kindTrigger`, `kindApproval`) SHALL expose the full static `Gate` tool contour (with `manage_chats` `configure` defaulting to the active group/topic, `edit`/`pin`/`unpin`/`delete`/cross-chat `chat_action`, and voice `reply_modes: text,voice`), whereas non-owner turns SHALL physically omit `Gate` tools and offer only non-mutating local `ChatTools` with `said.Theirs` framing.

#### Scenario: Pipeline: Non-main turns expose zero host or connector tools and frame non-owner words
- **GIVEN** an agent wired with `bash`, `journal`, `manage_chats`, skill tools, and connected MCP tools
- **WHEN** a non-owner turn runs in `"group:telegram:-1001"` or `"dm:telegram:77"` (including attempting `chat_action` `edit`, `pin`, `unpin`, and `delete`), and an owner-authored turn runs in `"group:telegram:-1001"` configuring the active room via `manage_chats` without specifying `address`
- **THEN** non-owner `engine.Request.Tools` physically omits `bash`, `journal`, `manage_chats`, skill tools, `tool_search`, and `tool_call`, refuses `chat_action` `edit`, `pin`, `unpin`, and `delete`, and frames non-owner text via `said.Theirs`, while the owner-authored group turn exposes the identical static `Gate` tool list, updates `-1001` via `manage_chats`, and permits `chat_action` moderation actions

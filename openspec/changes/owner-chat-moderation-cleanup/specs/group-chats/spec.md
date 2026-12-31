## MODIFIED Requirements

### Requirement: Hard non-main tool and context quarantine
Tool permissions SHALL be gated by user rather than session: owner turns (`isOwnerSession`, `ByOwner`, `kindTrigger`, `kindApproval`) SHALL expose the full `Gate` tool contour (plus room-scoped `configure_this_chat` in groups and `edit`/`pin`/`unpin`/`delete`/cross-chat `chat_action`), whereas non-owner turns SHALL physically omit all owner, host, connector, skill, trigger, journal, telemetry, and policy tools, offering only non-mutating local `ChatTools` and `said.Theirs` speaker framing.

#### Scenario: Pipeline: Non-main turns expose zero host or connector tools and frame non-owner words
- **GIVEN** an agent wired with `bash`, `journal`, `manage_chats`, skill tools, and connected MCP tools
- **WHEN** a non-owner turn runs in `"group:telegram:-1001"` or `"dm:telegram:77"` (including attempting `chat_action` `edit`, `pin`, `unpin`, and `delete`), and an owner-authored turn runs in `"group:telegram:-1001"`
- **THEN** non-owner `engine.Request.Tools` physically omits `bash`, `journal`, `manage_chats`, `configure_this_chat`, skill tools, `tool_search`, and `tool_call`, refuses `chat_action` `edit`, `pin`, `unpin`, and `delete`, and frames non-owner text via `said.Theirs`, while the owner-authored group turn exposes full `Gate` tools alongside room-scoped `configure_this_chat` and `chat_action` moderation actions

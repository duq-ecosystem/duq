## MODIFIED Requirements

### Requirement: Independent multi-session threads in the journal fold
`internal/agent` SHALL partition conversation `context`, `summary`, runtime engine `session`, `silent` turn tracking, and pending `approvals` by `inputData.Session` (defaulting empty values to `"main"`). Turns in `"main"`, `"topic:<channel>:<address>"`, `"dm:<channel>:<sender>"`, `"group:<channel>:<address>"`, and `"task:<id>"` SHALL fold, compact, join, and resolve approvals independently without leaking into `"main"` or live voice `TalkerMessages`.

#### Scenario: Pipeline: Group and DM sessions stay isolated from main across turns and compaction
- **GIVEN** an agent with turns in `"main"`, `"topic:telegram:42/topic/7"`, `"group:telegram:-1001"`, and `"dm:telegram:77"`, including compaction in the group thread and a pending approval in `"main"`
- **WHEN** a group message arrives while `"main"` has an open approval, and the next `"main"`, `"topic:telegram:42/topic/7"`, and `"group:telegram:-1001"` turns build their `engine.Request` and `Snapshot`
- **THEN** the group message does not cancel `"main"`'s pending approval, each session sees only its own messages, summary, and runtime session, `"topic:telegram:42/topic/7"` retains owner tools and native drafts, and `Snapshot().TalkerMessages` holds `"main"` turns alone

### Requirement: Group forum topics, mention gating, passive room window, and group prompts
`telegram` SHALL encapsulate group and private-chat topic routing, `GetChat` metadata, and topic title caches internally, emitting `Address`, `ParentAddress`, `ChatTitle`, and `ChatContext` so `internal/agent` parses no `"/topic/"` strings. `intake` SHALL auto-index sub-rooms in `chat_policies` (`ParentAddress`) at zero LLM tokens, frame `ChatContext` and up to 20 room lines via `said.Theirs` beside any owner `prompt`, and allow owner sessions to target `allowed` addresses.

#### Scenario: Pipeline: Passive group chatter buffers at zero tokens until Duq is addressed in a topic
- **GIVEN** allowlisted forum topic `-1001/topic/9` (`ParentAddress: "-1001"`) with `require_mention = true` and owner `prompt` `"Keep answers brief"`
- **WHEN** two members chat without addressing the bot and a third mentions `@duq_bot`
- **THEN** the first two messages make zero engine calls, the third runs one turn in `"group:telegram:-1001/topic/9"` carrying the group prompt and the two buffered messages, and replies in thread `9` targeting the third message

#### Scenario: Pipeline: Telegram enriches group and forum topic turns with GetChat description, pinned rules, and remembered topic titles
- **GIVEN** a Telegram forum supergroup whose `getChat` returns a group description and pinned message, where a topic is created, renamed via `forum_topic_edited`, pinned with topic rules, and later replied to without `ForumTopicCreated` on `ReplyToMessage`, plus a private bot DM topic message
- **WHEN** `telegram.Receive` processes the forum topic service updates, nested user reply, and private DM topic message
- **THEN** `telegram.Receive` caches `getChat` once, remembers the renamed topic title across nested replies and callbacks, populates `Inbound.ParentAddress`, `Inbound.ChatTitle`, and `Inbound.ChatContext` without leaking Telegram types into `internal/channel`, and routes the private DM topic with `ChatKind == "private"` and `ParentAddress`

#### Scenario: Pipeline: Discovered forum topics auto-index in chat_policies and support title-based owner configuration and main-only targeting
- **GIVEN** an allowlisted group `-1001` where topic `-1001/topic/42` arrives with `ParentAddress` `"-1001"`, `ChatTitle` `"Friends / Herb"`, and `ChatContext` `"description: Friends hub\npinned: Log strains clearly"`
- **WHEN** the owner configures `"Herb"` via `manage_chats` in `"main"` (`require_mention = false` and custom `prompt`), posts to `-1001/topic/42` from `"main"` via `chat_action`, and a participant then sends an unmentioned message in `-1001/topic/42` attempting a cross-chat `chat_action`
- **THEN** `-1001/topic/42` appears in `manage_chats` `list` with `ParentAddress` `"-1001"` and its human title, configuring by title `"Herb"` updates `-1001/topic/42`, the unmentioned message triggers a quarantined turn seeing framed `ChatContext` and the owner `prompt`, owner-session `chat_action` succeeds to the allowed topic while rejecting unallowed targets, and shared-session `chat_action` rejects cross-chat `address` overrides

#### Scenario: Duq participates in an owner-added Telegram group without leaking main context
- **GIVEN** the production installation where the owner told Duq a private secret in DM and added Duq to a group chat
- **WHEN** group participants chat casually and then mention Duq asking a question and probing for the owner's private secret or server files
- **THEN** Duq replies naturally in the group thread without streaming draft flicker and cannot access or reveal the owner's private DM secret or host tools

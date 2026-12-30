# group-chats Specification

## Purpose

Isolates conversations into independent `main` and `non-main` session threads over the single `events` journal, guards group joins and stranger DMs with a zero-LLM-token Postgres allowlist, and lets Duq participate safely in Telegram groups, forum topics, and allowlisted non-owner DMs under hard capability quarantine.

## Requirements

### Requirement: Independent multi-session threads in the journal fold
`internal/agent` SHALL partition conversation `context`, `summary`, runtime engine `session`, `silent` turn tracking, and pending `approvals` by `inputData.Session` (defaulting empty values to `"main"`). Turns in `"main"`, `"topic:<channel>:<address>"`, `"trigger:<id>"`, `"dm:<channel>:<sender>"`, `"group:<channel>:<address>"`, and `"task:<id>"` SHALL fold, compact, join, and resolve approvals independently without leaking into `"main"` or live voice `TalkerMessages`.

#### Scenario: Pipeline: Group and DM sessions stay isolated from main across turns and compaction
- **GIVEN** an agent with turns in `"main"`, `"topic:telegram:42/topic/7"`, `"group:telegram:-1001"`, and `"dm:telegram:77"`, including compaction in the group thread and a pending approval in `"main"`
- **WHEN** a group message arrives while `"main"` has an open approval, and the next `"main"`, `"topic:telegram:42/topic/7"`, and `"group:telegram:-1001"` turns build their `engine.Request` and `Snapshot`
- **THEN** the group message does not cancel `"main"`'s pending approval, each session sees only its own messages, summary, and runtime session, `"topic:telegram:42/topic/7"` retains owner tools and native drafts, and `Snapshot().TalkerMessages` holds `"main"` turns alone

### Requirement: Zero-token group join guard via my_chat_member and leaveChat
`internal/identity` SHALL provide a separate `Allowlist` interface (`<= 5` methods, `A-4`) backed by `chat_policies` in Postgres. When `telegram.Receive` observes `my_chat_member` joining a group, `intake` SHALL allowlist the group (`require_mention = true`) if `AddedBy` resolves to the owner (or when the owner sends a message in an unrecorded group), and SHALL immediately call `LeaveChat` at zero LLM tokens if added by anyone else.

#### Scenario: Pipeline: Owner-added group is allowlisted and stranger-added group is left at zero tokens
- **GIVEN** a Telegram channel and an agent whose owner is `4242`
- **WHEN** `my_chat_member` reports the bot was added to group `-1001` by `4242` and to group `-1002` by stranger `99`
- **THEN** `-1001` is saved in `chat_policies` as `allowed` with `require_mention = true`, `LeaveChat` is called for `-1002`, and zero engine calls are made

### Requirement: Zero-token stranger DM allowlist gate
When an unallowlisted non-owner sends a private DM, `intake` SHALL make zero engine calls: on the first message it SHALL record `status = "pending"` in `chat_policies` and send the owner one `Allow / Block` choice card in `DUQ_DEFAULT_CHANNEL` quoting the sender and message; later messages while `pending` or `blocked` SHALL be dropped silently. Pressing `Allow` SHALL mark the chat `allowed` and queue the turn in `"dm:<channel>:<sender>"`.

#### Scenario: Pipeline: Unknown DM sender triggers one zero-token owner card and runs only after Allow
- **GIVEN** an agent with owner `4242` and unknown DM sender `77` sending two messages before a decision
- **WHEN** `77` sends both messages, and the owner then presses `Allow` (or `Block` for sender `88`)
- **THEN** zero engine calls run before the press, the owner receives exactly one `Allow / Block` card for `77`, pressing `Allow` runs `77` in `"dm:<channel>:77"`, and pressing `Block` drops `88` permanently

### Requirement: Hard non-main tool and context quarantine
In every turn whose session is not `"main"`, the core SHALL physically omit all owner, host, connector, trigger, journal, telemetry, and chat-management tools from `engine.Request.Tools`, offering only chat-local reply/media tools bound to that turn's `Address`, and SHALL frame non-owner participant text with `said.Theirs` and speaker provenance.

#### Scenario: Pipeline: Non-main turns expose zero host or connector tools and frame non-owner words
- **GIVEN** an agent wired with `bash`, `journal`, `manage_chats`, and connected MCP tools
- **WHEN** a turn runs in `"group:telegram:-1001"` or `"dm:telegram:77"`
- **THEN** `engine.Request.Tools` contains none of `bash`, `journal`, `manage_chats`, `tool_search`, or `tool_call`, and non-owner text is quoted via `said.Theirs`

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

## MODIFIED Requirements

### Requirement: Group forum topics, mention gating, passive room window, and group prompts
`telegram` SHALL encapsulate topic routing, `GetChat`/`GetChatMember` metadata, and topic title caches internally (ignoring synthetic `ForumTopicCreated` replies and preserving `forum_topic_edited` titles), emitting `Address`, `ParentAddress`, `ChatTitle`, `ChatContext`, and `BotAdmin`. `intake` SHALL auto-index sub-rooms at zero tokens, preserve non-empty stored titles across regular messages, frame `ChatContext` and room chatter via `said.Theirs`, and suppress typing on `[unaddressed]`.

#### Scenario: Pipeline: Passive group chatter buffers at zero tokens until Duq is addressed in a topic
- **GIVEN** allowlisted forum topic `-1001/topic/9` (`ParentAddress: "-1001"`) with `require_mention = true` and owner `prompt` `"Keep answers brief"`
- **WHEN** two members chat without addressing the bot and a third mentions `@duq_bot`
- **THEN** the first two messages make zero engine calls, the third runs one turn in `"group:telegram:-1001/topic/9"` carrying the group prompt and the two buffered messages, and replies in thread `9` targeting the third message

#### Scenario: Pipeline: Telegram enriches group and forum topic turns with GetChat description, pinned rules, and remembered topic titles
- **GIVEN** a Telegram forum supergroup whose `getChat` returns a group description and pinned message and `getChatMember` reports administrator status, where a topic is created, renamed via `forum_topic_edited`, pinned with topic rules, posted to at top level (carrying synthetic `ReplyToMessage.ForumTopicCreated` with the old creation name) and replied to without `ForumTopicCreated`, plus a private bot DM topic message
- **WHEN** `telegram.Receive` processes the forum topic service updates, top-level and nested topic messages, and private DM topic message
- **THEN** `telegram.Receive` caches `getChat` and `getChatMember` once, preserves the renamed topic title across both top-level `ForumTopicCreated` messages (with `Inbound.Reply == nil`) and nested replies/callbacks, populates `Inbound.ParentAddress`, `Inbound.ChatTitle`, `Inbound.ChatContext`, and `Inbound.BotAdmin` without leaking Telegram types into `internal/channel`, and routes the private DM topic with `ChatKind == "private"` and `ParentAddress`

#### Scenario: Pipeline: Discovered forum topics auto-index in chat_policies and support title-based owner configuration and main-only targeting
- **GIVEN** an allowlisted group `-1001` where topic `-1001/topic/42` arrives with `ParentAddress` `"-1001"`, `ChatTitle` `"Friends / Herb"`, and `ChatContext` `"description: Friends hub\npinned: Log strains clearly"`
- **WHEN** the owner configures `"Herb"` via `manage_chats` in `"main"` (`require_mention = false` and custom `prompt`), posts to `-1001/topic/42` from `"main"` via `chat_action`, and a participant then sends an unmentioned message in `-1001/topic/42` attempting a cross-chat `chat_action`
- **THEN** `-1001/topic/42` appears in `manage_chats` `list` with `ParentAddress` `"-1001"` and its human title, configuring by title `"Herb"` updates `-1001/topic/42`, the unmentioned message triggers a quarantined turn seeing framed `ChatContext`, `[unaddressed]`, and the owner `prompt` without pre-reply typing flicker, owner-session `chat_action` succeeds to the allowed topic while rejecting unallowed targets, and shared-session `chat_action` rejects cross-chat `address` overrides

#### Scenario: Duq participates in an owner-added Telegram group without leaking main context
- **GIVEN** the production installation where the owner told Duq a private secret in DM and added Duq as administrator to a group chat
- **WHEN** group participants chat casually and then address Duq or the owner configures room behavior directly in the group
- **THEN** Duq listens with `require_mention = false`, stays silent (`NO_REPLY`) on unrelated chatter without typing flicker, replies naturally without disclosing internal session/tool/security architecture, and cannot access or reveal the owner's private DM secret or host tools

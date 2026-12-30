## MODIFIED Requirements

### Requirement: Group forum topics, mention gating, passive room window, and group prompts
`telegram` SHALL route forum topics under `<chat_id>/topic/<thread_id>`, cache `GetChat` descriptions, pins, and topic titles internally, and emit `ChatTitle` and `ChatContext`. `intake` SHALL auto-index seen topics in `chat_policies` at zero LLM tokens, `context.go` SHALL frame `ChatContext` and up to 20 buffered room messages via `said.Theirs` beside any owner `prompt` (`manage_chats`), and `"main"` MAY target `allowed` addresses on `chat_action`.

#### Scenario: Pipeline: Passive group chatter buffers at zero tokens until Duq is addressed in a topic
- **GIVEN** allowlisted forum topic `-1001/topic/9` with `require_mention = true` and owner `prompt` `"Keep answers brief"`
- **WHEN** two members chat without addressing the bot and a third mentions `@duq_bot`
- **THEN** the first two messages make zero engine calls, the third runs one turn in `"group:telegram:-1001/topic/9"` carrying the group prompt and the two buffered messages, and replies in thread `9` targeting the third message

#### Scenario: Pipeline: Telegram enriches group and forum topic turns with GetChat description, pinned rules, and remembered topic titles
- **GIVEN** a Telegram forum supergroup whose `getChat` returns a group description and pinned message, where a topic is created, renamed via `forum_topic_edited`, pinned with topic rules, and later replied to without `ForumTopicCreated` on `ReplyToMessage`
- **WHEN** `telegram.Receive` processes the forum topic service updates and nested user reply
- **THEN** `telegram.Receive` caches `getChat` once, remembers the renamed topic title across nested replies and callbacks, and populates `Inbound.ChatTitle` and `Inbound.ChatContext` without leaking Telegram types into `internal/channel`

#### Scenario: Pipeline: Discovered forum topics auto-index in chat_policies and support title-based owner configuration and main-only targeting
- **GIVEN** an allowlisted group `-1001` where topic `-1001/topic/42` arrives with `ChatTitle` `"Friends / Herb"` and `ChatContext` `"description: Friends hub\npinned: Log strains clearly"`
- **WHEN** the owner configures `"Herb"` via `manage_chats` in `"main"` (`require_mention = false` and custom `prompt`), posts to `-1001/topic/42` from `"main"` via `chat_action`, and a participant then sends an unmentioned message in `-1001/topic/42` attempting a cross-chat `chat_action`
- **THEN** `-1001/topic/42` appears in `manage_chats` `list` with its human title, configuring by title `"Herb"` updates `-1001/topic/42`, the unmentioned message triggers a quarantined turn seeing framed `ChatContext` and the owner `prompt`, `"main"` `chat_action` succeeds to the allowed topic while rejecting unallowed targets, and `non-main` `chat_action` rejects cross-chat `address` overrides

#### Scenario: Duq participates in an owner-added Telegram group without leaking main context
- **GIVEN** the production installation where the owner told Duq a private secret in DM and added Duq to a group chat
- **WHEN** group participants chat casually and then mention Duq asking a question and probing for the owner's private secret or server files
- **THEN** Duq replies naturally in the group thread without streaming draft flicker and cannot access or reveal the owner's private DM secret or host tools

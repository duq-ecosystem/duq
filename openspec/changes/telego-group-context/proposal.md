# Proposal: telego-group-context

## Why

Telegram supergroups and forum topics carry rich native room metadata — group descriptions ("About"), group and topic pinned messages, and forum topic creation/rename events — yet Duq currently discovers topics only by opaque `<chat_id>/topic/<thread_id>` identifiers when a top-level message quotes `ForumTopicCreated`, drops topic names on nested replies and callbacks, ignores `GetChat` descriptions and pinned messages, and does not auto-index discovered forum topics by human title in `chat_policies`. As a result, Duq cannot automatically see all active topics of an allowlisted group by name or orient itself from the group's description and pinned instructions without manual configuration, nor can the owner configure a discovered topic by name from DM in one sentence.

## What Changes

- **Telegram adapter room metadata via `telego` & `telegoutil` (`internal/channel/telegram`):** Keep all Telegram-specific logic sealed inside `internal/channel/telegram`. Use `telego.Bot.GetChat` (cached per group chat with TTL and updated on live `NewChatTitle`, `PinnedMessage`, `ForumTopicCreated`, and `ForumTopicEdited` service updates) plus `telegoutil` helpers to track each group's title, description, and pinned message as well as each forum topic's human title and topic-pinned message across nested replies and callbacks, emitting zero-text metadata updates on room/topic title or pin changes and populating `Inbound.ChatTitle` and a single platform-agnostic `Inbound.ChatContext` string on `internal/channel`.
- **Automatic forum topic indexing, title resolution, and room context framing (`internal/agent`):** Auto-register and refresh seen forum topics of allowlisted groups in `chat_policies` with their human `Title` (at zero LLM tokens, inheriting group-level `Prompt` when unset), resolve topic/group targets in `manage_chats` by exact `address` or unique human title match so the owner can tune `require_mention` and private `prompt` by topic name in DM, frame `ChatContext` via `said.Theirs` inside `nonMainMessageSeen`, and let `"main"` turns target an explicitly `allowed` chat `address` on `chat_action` while keeping `non-main` sessions strictly quarantined to their own room.

## Capabilities

### Modified Capabilities
- `group-chats`: Enrich Telegram group and forum topic turns with `telego` `GetChat` description/pinned room context, persistent topic title memory across nested replies and service updates, zero-token topic auto-indexing and title lookup in `manage_chats`, and owner `"main"` publishing to allowlisted rooms.

## Impact

- `internal/channel/channel.go` (1 field `ChatContext string` on `Inbound`; zero Telegram types or interfaces)
- `internal/channel/telegram/` (`group.go`, `receive.go`, `send.go`, `rich.go`, `telegram.go`, `group_test.go`)
- `internal/agent/` (`intake.go`, `chats.go`, `context.go`, `events.go`, `rich.go`, `turns.go`, `group_test.go`)

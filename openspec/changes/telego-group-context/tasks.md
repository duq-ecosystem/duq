# Tasks: telego-group-context

- [x] 1. Add generic `ChatContext string` field to `channel.Inbound` in `internal/channel/channel.go` with zero Telegram-specific interfaces or types.
- [x] 2. Implement `telego` `GetChat` room metadata caching (`Description`, `PinnedMessage`), `telegoutil` usage, and forum topic title/pin tracking (`ForumTopicCreated`, `ForumTopicEdited`, `NewChatTitle`, `PinnedMessage`) inside `internal/channel/telegram`.
- [x] 3. Implement zero-token forum topic auto-indexing in `chat_policies`, base-group prompt inheritance, unique title resolution in `manage_chats`, `said.Theirs`-framed `ChatContext` in `nonMainMessageSeen`, and `"main"`-only allowlisted `address` targeting in `chat_action`.
- [x] 4. Add pipeline and unit tests for `telego` `GetChat` + topic service updates, auto-indexing, title-based `manage_chats` configuration, `ChatContext` framing, and cross-chat quarantine enforcement; verify on live production (`A-13`).

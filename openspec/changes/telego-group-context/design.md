# Design: telego-group-context

## Port Boundary (Zero Leaky Abstractions)

Per `A-2` and `A-4`, no Telegram-specific method, struct, or `/topic/` concept is added to `internal/channel`. `channel.Inbound` gains one stdlib `string` field:
- `ChatContext string`: optional platform-supplied room description and pinned context.

All `telego` calls (`bot.GetChat` -> `ChatFullInfo.Description` & `PinnedMessage`), `telegoutil` builders (`telegoutil.ID`, `telegoutil.ReactionEmoji`, `telegoutil.ParseCommandPayload`), forum service message handling (`ForumTopicCreated`, `ForumTopicEdited`, `GeneralForumTopicUnhidden`, `NewChatTitle`, `PinnedMessage`), and `(chatID, threadID)` title/pin caching live exclusively inside `internal/channel/telegram`.

## Telegram Room Metadata Cache (`internal/channel/telegram`)

- `Channel` maintains a mutex-guarded map `chats map[int64]*groupMeta` holding:
  - `title`, `description`, `pinned` (extracted via `Text`, `Caption`, or `richMessageText(RichMessage)`), and `fetchedAt` (refreshed via `bot.GetChat` at most once per 5 minutes per group chat; failures are logged at `Debug` and cached so transient errors or minimal test doubles never block message delivery).
  - `topics map[int]topicMeta` (`name`, `pinned`) updated whenever `ForumTopicCreated`, `ForumTopicEdited`, `ReplyToMessage.ForumTopicCreated`, or a topic `PinnedMessage` is observed.
- When a non-bot group service message updates room metadata (`ForumTopicCreated`, `ForumTopicEdited`, `NewChatTitle`, `PinnedMessage`), `takeMessage` updates `chats` and hands `accept` a textless `Inbound` (`ChatKind: "group"`, `Address`, `ChatTitle`, `ChatContext`) so `intake` syncs `chat_policies.title` at zero LLM tokens without starting a turn.
- When `my_chat_member` reports the bot left or was kicked (`!Joined`), `chats[chatID]` is evicted.

## Platform-Agnostic Topic Auto-Indexing & Context (`internal/agent`)

- `admitGroup` auto-upserts seen sub-addresses (`<base>/topic/<id>`) of an `allowed` group into `chat_policies` (`Status: ChatStatusAllowed`, `Title: m.ChatTitle`, `RequireMention: basePolicy.RequireMention`, `Prompt: ""`) and refreshes `Title` whenever `m.ChatTitle` changes.
- `resolveGroupPolicy` inherits `basePolicy.Prompt` whenever a sub-address policy has empty `Prompt`, so group-wide prompts apply automatically unless overridden per topic.
- `manage_chats` (`configure`, `allow`, `block`, `delete`) resolves `address` either by exact `address` or, when not found directly, by unique case-insensitive `Title` / topic-name match among `ListChats`, enabling natural owner commands in DM (`"in topic Шмаль reply without mention"`).
- `nonMainMessageSeen` renders `t.input.ChatContext` framed with `said.Theirs` (`[chat context (description / pinned): ...]`) above `[group prompt (owner): ...]`.
- In `"main"` turns only, `chat_action` accepts an optional `address` parameter validated against `allowlist` (`ChatStatusAllowed`); in `non-main` turns any foreign `address` is rejected.

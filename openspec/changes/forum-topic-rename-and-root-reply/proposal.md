## Why

Live Telegram Web acceptance testing in a multi-topic forum supergroup exposed two edge cases on long-lived renamed forum topics:
1. Telegram attaches the original `ForumTopicCreated` root service message as `ReplyToMessage` on every top-level message in a topic. `recordReplyTopic` overwrote `forum_topic_edited` renames back to the stale creation-time title, `syncAllowedGroupRoom` overwrote owner-configured titles on regular messages, and `configure_this_chat` lacked an optional `title` field for pre-renamed topics.
2. `extractReplyInfo` treated `ReplyToMessage.ForumTopicCreated` as a user reply, injecting a bogus `[reply_to message_id=<thread_id>]` header on every top-level topic message.

## What Changes

- In `internal/channel/telegram`:
  - `recordReplyTopic` populates the topic title cache via `ensureTopicNameIfEmpty` so fallback `ForumTopicCreated` headers never clobber `forum_topic_edited` renames.
  - `extractReplyInfo` ignores `ReplyToMessage` when `ForumTopicCreated != nil`, matching `isReplyToBot`.
- In `internal/agent`:
  - Add optional `title` to `configure_this_chat` so the owner can update a pre-renamed room/topic title in-place.
  - Preserve non-empty stored `chat_policies.title` across regular user messages in `syncAllowedGroupRoom` (updating stored titles only when empty or on explicit metadata service updates) and prefer the room's stored `policy.Title` in `groupInput`.

## Capabilities

### Modified Capabilities
- `group-chats`: Preserve renamed forum topic titles across top-level messages and cold restarts, and omit synthetic `ForumTopicCreated` thread-root replies from `Inbound.Reply`.

## Impact

- `internal/channel/telegram` (`group_meta.go`, `receive.go`, `group_test.go`)
- `internal/agent` (`intake.go`, `chats.go`, `group_test.go`)

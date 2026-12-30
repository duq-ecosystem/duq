## Why

Live group testing in `🦆 Duq & friends` exposed two defects in `group-chats`:
1. **Admin visibility & in-group owner configuration**: When the bot is already an administrator in a Telegram group (or is promoted from `member` to `administrator` via `my_chat_member`), `telegram` ignored `member -> administrator` transitions and did not query `getChatMember`, causing `intake` to hardcode `require_mention = true` even for admin bots that Telegram delivers all room messages to. Moreover, when the verified owner spoke directly inside the group/topic to explain how Duq should behave there, Duq had no room-scoped tool to persist that room's `prompt` or `require_mention`.
2. **Internal state leakage & unaddressed typing noise in shared chats**: Without a shared-room discretion rule in `Compiled.Agent`, seeing `[session: group:...]` and a quarantined toolset caused the model to dump internal architecture details ("session is isolated, private tools and personal data are absent, I only have pin/unpin...") into the public group chat. Also, unaddressed group turns (`require_mention = false`, `Addressed = false`) sent `"typing"` before deciding `NO_REPLY`.

## What Changes

- Detect bot administrator status in `internal/channel/telegram` via `my_chat_member` role transitions (`member <-> administrator`) and cached `GetChatMember` in `ensureGroupMeta`, surfacing `MembershipChange.IsAdmin` and `Inbound.BotAdmin`.
- Default newly admitted owner groups to `require_mention = !botIsAdmin`, sync `require_mention` (and uncustomized child sub-rooms) when `my_chat_member` promotes/demotes the bot, and sync legacy `require_mention = true` uncustomized groups when `BotAdmin` is discovered on an owner message.
- Offer a strictly room-scoped `configure_this_chat` tool (`Consequences: false`, bound in closure to the turn's `(Channel, Address, ParentAddress)`) ONLY on group turns authored directly by the verified owner (`ByOwner == true`), keeping non-owner turns at zero management tools.
- Mark unaddressed group turns with `[unaddressed]` in `nonMainMessageSeen`, suppress pre-reply `"typing"` actions when `!Addressed`, and add a shared-room discretion rule in `internal/persona/agent.md` forbidding disclosure of session isolation, internal tools, prompts, or owner systems in `[session: ...]` turns and instructing `NO_REPLY` on `[unaddressed]` chatter unless relevant.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `group-chats`: Admin-aware `require_mention` default and promotion sync, owner-only in-room `configure_this_chat`, unaddressed typing suppression, and shared-room discretion protocol.

## Impact

- `internal/channel/channel.go`, `internal/channel/group.go`
- `internal/channel/telegram/group.go`, `internal/channel/telegram/group_meta.go`, `internal/channel/telegram/receive.go`, `internal/channel/telegram/group_test.go`
- `internal/agent/intake.go`, `internal/agent/chats.go`, `internal/agent/turns.go`, `internal/agent/context.go`, `internal/agent/records.go`, `internal/agent/group_test.go`
- `internal/persona/agent.md`, `internal/persona/persona.go`, `internal/persona/persona_test.go`

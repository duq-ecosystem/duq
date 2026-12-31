# Proposal: owner-user-tool-scope

## Why

Tool permissions in shared group chats and forum topics were previously gated by session (`main`/`topic:*` vs `ExternalGate` on group `kindTrigger` vs `ChatTools` on live group turns), which stripped owner tools (`skill_read`, MCP connectors, host tools) whenever the owner spoke directly inside a group topic (such as dropping raw strain notes into `4:20` where the topic `prompt` references a skill). In addition, `chat_action` lacked a `delete` action (`deleteMessage`) needed for moderation and cleanup workflows like replacing a raw note in `4:20` with a formatted card.

## What Changes

- Gate tool availability by **turn author (`owner` vs `non-owner`)** rather than by session:
  - Every owner-initiated turn (`isOwnerSession`, `ByOwner`, `kindTrigger`, `kindApproval`) across all sessions receives the full owner `Gate` tool contour (plus room-scoped `configure_this_chat` in group sessions and cross-chat/`delete` `chat_action`), removing the redundant intermediate `ExternalGate` tier.
  - Every non-owner turn (non-owner group participants and allowlisted stranger DMs) physically omits all owner, host, connector, skill, trigger, journal, telemetry, and policy tools, exposing only address-bound non-delete `ChatTools` and `said.Theirs` speaker framing.
- Add 1-method optional port `channel.MessageDeleter` (`Delete(ctx, address, messageID)`) implemented by `telegram.Channel` (`DeleteMessage`) and `channeltest.Channel` (`Contract` / `RichContract`), and add owner-only `action: "delete"` to `chat_action`.

## Capabilities

### Modified Capabilities
- `group-chats`: Gate tool permissions by user (`owner` vs `non-owner`) instead of by session while keeping conversation context isolated per session.
- `rich-replies`: Add 1-method `channel.MessageDeleter` port (`A-4`) and owner-only `delete` action in `chat_action`.
- `skills`: Expose all four static skill tools via `Gate` on owner-initiated turns across all sessions (including live `ByOwner` turns and `kindTrigger` turns in group topics) while physically omitting them on non-owner turns.
- `triggers`: Run group triggers in `"group:<channel>:<address>"` through the unified owner `Gate` instead of a separate `ExternalGate`.

## Impact

- `internal/channel/rich.go`, `internal/channel/telegram/rich.go`, `internal/channel/channeltest/{rich.go,contract.go}`
- `internal/agent/{agent.go,approval.go,context.go,events.go,intake.go,rich.go,trigger.go,turns.go}` and tests
- `cmd/duq/{core.go,client_skills.go,client_skills_test.go}`
- `AGENTS.md`

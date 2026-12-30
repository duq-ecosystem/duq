# Proposal: topic-sessions

## Why
Every conversation place in Duq — the owner's flat DM (`main`), each private bot DM topic, each allowlisted group, and each allowlisted group forum topic — needs its own persistent journal session and independent `context.compacted` compaction without leaking Telegram `"/topic/"` syntax into `internal/agent`, and recurring triggers (`triggers`) must execute directly inside the persistent session of their target chat or topic so follow-up questions in that room see the full run context naturally.

## What Changes
- **SOLID Telegram topic boundary (`ParentAddress`)**: Add `ParentAddress` to `channel.Inbound` and `identity.ChatPolicy` (`chat_policies.parent_address` in `0024_topic_sessions.sql` with backfill). Handle both group forum topics and private bot DM topics inside `internal/channel/telegram`, removing all `"/topic/"` string parsing from `internal/agent`.
- **One place = one persistent session**: Route owner private bot DM topics to `"topic:<channel>:<address>"` (full owner tools + native `Draft`) alongside `"main"`, `"group:<channel>:<address>"`, and `"dm:<channel>:<sender>"`, and scope pending approval cancellation and continuation to the requesting session.
- **In-session trigger targeting**: Add `Channel` and `Address` to `triggers.Trigger` (`0024_topic_sessions.sql`), `trigger_create`, and `trigger_update` (defaulting to the active non-default topic or resolving allowlisted rooms by address or human title), and execute fired triggers directly inside the target place's persistent session while restricting group triggers to external connector tools plus `ChatTools` (excluding host/admin/private-journal tools).

## Capabilities

### Modified Capabilities
- `group-chats`: Seal topic addressing behind `ParentAddress`, add `"topic:<channel>:<address>"` owner topic sessions and session-scoped approvals, and eliminate `"/topic/"` parsing from `internal/agent`.
- `triggers`: Persist target `(channel, address)` on triggers, resolve targets by active topic or human title, and execute `kind: "trigger"` directly in the target chat/topic persistent session with external-only tool isolation in shared groups.

## Impact
- `internal/migrations/0024_topic_sessions.sql`
- `internal/channel`, `internal/channel/telegram`
- `internal/identity`, `internal/identity/postgres`, `internal/identity/identitytest`
- `internal/triggers`, `internal/triggers/postgres`, `internal/triggers/triggerstest`, `internal/triggers/runner`
- `internal/agent`, `cmd/duq`

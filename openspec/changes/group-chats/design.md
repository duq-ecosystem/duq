# Design

## Context

`internal/agent/events.go` currently maintains one flat `context []entry`, one `summary`, and one runtime CLI `session` on `state`, while `internal/channel/telegram/receive.go` ignores every update outside `ChatTypePrivate` and `internal/agent/intake.go` answers any non-owner sender with a hardcoded rejection. See `proposal.md` for motivation.

## Goals / Non-Goals

**Goals:**
- Provide clean, lightweight multi-session isolation (`threads` in `internal/agent`) over the existing append-only `events` table (`A-6`) with zero destructive migration and full backward compatibility.
- Prevent LLM token drain and unsolicited group joins at the door via a zero-LLM-token Postgres `Allowlist` (`my_chat_member` + `leaveChat` for groups; one 0-token `Allow / Block` owner card for unknown DM senders).
- Enforce **Google DeepMind CaMeL** / **OpenClaw** `main` vs `non-main` capability quarantine structurally in Go code (`A-12`): `non-main` sessions never receive host/private/MCP tools and never read `"main"` history or owner memory.
- Keep every port interface at most 5 methods (`A-4`) and preserve boot-sealed `engine.Request.System` (`prompt-cache`).

**Non-Goals:**
- Multi-role CRM tiers (`friend` vs `alien` custom tool matrices or LLM stranger interviews).
- Native adapters for WhatsApp, Discord, or Slack (secondary platforms connect via external two-way MCP servers per `A-17`).
- Long-term semantic memory extraction itself (tracked separately in `DUQ-1`, which consumes the `main` / `dm:*` / `group:*` session scopes introduced here).

## Decisions

1. **`threads` multi-session state fold (`internal/agent/events.go`, `ledger.go`, `context.go`, `joining.go`):**
   - `inputData` gains `Session string` (`json:"session,omitempty"`). Empty `Session` normalizes via `sessionKey(s string) string` to `"main"`.
   - Extract per-session fields into `type thread struct { context []entry; summary string; session string; silent map[int64]bool }` stored in `state.threads map[string]*thread`.
   - Canonical session keys:
     - `"main"`: owner private DMs, paired `duq-node` turns, triggers, connector signals, version greetings, and core notices.
     - `"dm:<channel>:<sender>"`: allowlisted non-owner private DM conversation.
     - `"group:<channel>:<address>"`: allowlisted group or forum topic (Telegram encodes forum topics in `Address` as `<chat_id>/topic/<thread_id>` so each topic gets its own isolated thread and routes outbound replies with `MessageThreadID`).
     - `"task:<id>"`: general primitive for future isolated background runs.
   - `ledger.publishSnapshot` populates `TalkerMessages` from `"main"` alone so live voice nodes only reflect the owner's primary conversation.
   - `joining.offered` requires `in.sessionKey() == j.turn.sessionKey()`, and in `"main"` requires `in.input.User == j.turn.input.User`.

2. **Zero-token `identity.Allowlist` & Postgres `chat_policies` (`0023_chat_allowlist.sql`):**
   - `identity.Identity` already has 5 methods (`A-4`). Add a separate 4-method `identity.Allowlist` interface in `internal/identity`:
     - `ResolveChat(ctx context.Context, channel, address string) (ChatPolicy, bool, error)`
     - `PutChat(ctx context.Context, policy ChatPolicy) error`
     - `DeleteChat(ctx context.Context, channel, address string) error`
     - `ListChats(ctx context.Context, channel string) ([]ChatPolicy, error)`
   - Table `chat_policies` columns: `channel text`, `address text`, `kind text` (`'dm' | 'group'`), `status text` (`'allowed' | 'pending' | 'blocked'`), `title text`, `sender_id text`, `require_mention boolean NOT NULL DEFAULT true`, `prompt text NOT NULL DEFAULT ''`, `pending_text text NOT NULL DEFAULT ''`, `updated_at timestamptz NOT NULL DEFAULT now()`, `PRIMARY KEY (channel, address)`.
   - **Group join guard:** `telegram.Receive` subscribes to `"my_chat_member"` and emits `Inbound.Membership` (`Joined bool`, `AddedBy string`, `Title string`); `telegram.Channel` implements 1-method `channel.GroupLeaver` (`LeaveChat(ctx, address) error`). When `Joined` is true: if `AddedBy` resolves to `user.Owner`, `intake` upserts `status = 'allowed', kind = 'group', require_mention = true`; otherwise `intake` immediately calls `LeaveChat` (**0 LLM tokens**). If the bot left/was kicked (`Joined == false`), `DeleteChat` removes it. If the owner writes in an unrecorded group, `intake` auto-allowlists it. Messages from unallowlisted groups where the sender is not the owner trigger `LeaveChat` and are dropped.
   - **Stranger DM gate:** When `!byOwner` sends a private DM:
     - No row -> insert `status = 'pending'` with `pending_text` and send one 0-token `SendChoices` card (`allow:<channel>:<address>` / `block:<channel>:<address>`) to the owner in `DUQ_DEFAULT_CHANNEL` quoting the sender name and first message via `channel.Plain`.
     - `pending` or `blocked` -> drop silently at **0 LLM tokens**.
     - Owner taps `Allow` -> update `status = 'allowed'` and append the stored first message as an `input.received` in `"dm:<channel>:<sender>"`. Owner taps `Block` -> update `status = 'blocked'`.

3. **Hard `non-main` capability quarantine (`internal/agent/turns.go`):**
   - For any turn where `t.sessionKey() != "main"`, `turns.answer` does **not** pass `tr.tools(...)` (which holds `nest/bash`, `nodes`, `triggers`, `journal`, `telemetry`, `manage_chats`, and `discovery` over MCP/A2A connectors). Instead, it constructs a minimal `tools.Provider` containing **only** safe chat-local tools bound to `(t.input.Channel, t.input.Address)` (`chat_action` and `send_file`).
   - Every non-owner message in `"dm:*"` and `"group:*"` is formatted with untrusted speaker provenance (`[chat: ..., from: <name> (id:<sender>); non-owner participant]`) and its text quoted/delimited via `said.Theirs`.

4. **Group UX: passive room window, `require_mention`, per-group `prompt`, and no draft flicker:**
   - `Inbound` carries `ChatKind` (`"private" | "group"`), `ChatTitle`, `SenderName`, and `Addressed bool` (`true` in private chats, or in groups when the message mentions `@<bot_username>`, starts with a `/command` for the bot, or replies directly to a message authored by the bot).
   - In an allowlisted group with `RequireMention == true` and `Addressed == false`, `intake` appends the message to an in-memory bounded ring buffer per `(channel, address)` (up to 20 recent room messages) and returns `nil` (**0 LLM tokens**). When an addressed message arrives, `intake` drains/snapshots the recent unaddressed room lines into `inputData.RoomContext` (`said.Theirs`-framed) and injects `[group prompt (owner): <policy.Prompt>]` when `policy.Prompt != ""`.
   - `turns.ensureDraft` skips `channel.Drafts` when `strings.HasPrefix(t.sessionKey(), "group:")`, sending a best-effort `SendAction("typing")` instead and delivering the final answer as a reply (`ReplyTo: t.input.MessageID`) when `ReplySender` is available.
   - Owner-only tool `manage_chats` (`Consequences: false`, wired in `"main"` only) lets the owner list policies, set `status` (`allowed` / `blocked`), toggle `require_mention`, and set/clear a group's `prompt`.

## Risks / Trade-offs

- **[Risk] Bot added to a high-traffic group with `require_mention = false` burns tokens** → Default `require_mention` to `true` on every newly allowlisted group; only the owner can set `require_mention = false` via `manage_chats`.
- **[Risk] Prompt injection from group member attempting to invoke owner tools or read `"main"`** → Structural air-gap: `"main"` messages and owner tools are absent from `engine.Request` in all `non-main` turns (CaMeL quarantined-LLM principle).
- **[Risk] Forum topic General thread (`message_thread_id == 1` vs `0`) quirks in Telegram Bot API** → Use `m.MessageThreadID` only when `m.IsTopicMessage` is true, matching Telegram's forum routing contract.

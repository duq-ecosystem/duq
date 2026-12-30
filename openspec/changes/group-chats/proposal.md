# Proposal

## Why

Duq currently rejects every non-private Telegram update and every non-owner message (`telegram-text-turn`, `owner-identity`), and folds the entire `events` journal into a single global conversation context. Enabling Duq to participate naturally in Telegram groups, forum supergroups, and allowlisted non-owner DMs without contaminating or leaking the owner's primary session requires clean multi-session isolation (`main` vs `non-main`), a zero-LLM-token entry allowlist, and hard capability-based tool quarantine (**Google DeepMind CaMeL** / **OpenClaw** standard).

## What Changes

- **Multi-session `threads` in `internal/agent`:**
  - Add optional `Session string` (`json:"session,omitempty"`, empty normalized to `"main"` for full backward compatibility with existing journals) on `inputData`.
  - Partition per-conversation state in `internal/agent/events.go` (`context`, `summary`, runtime CLI `session`, and `silent` set) into `threads map[string]*thread` so `"main"`, `"dm:<channel>:<sender>"`, `"group:<channel>:<address>"` (including forum topics `<chat_id>/topic/<thread_id>`), and future `"task:<id>"` sessions fold, compact, and cache runtime sessions independently without resetting `"main"`.
  - Scope voice `Snapshot` (`TalkerMessages`) exclusively to `"main"`, enforce session- and sender-aware turn joining in `joining.go`, and add an optional `session` filter to the owner's `journal` lookback tool.
- **Zero-LLM-token entry `Allowlist` (`internal/identity`, `internal/migrations`):**
  - Add a separate `identity.Allowlist` interface (`<= 5` methods per `A-4`) backed by table `chat_policies` in Postgres storing `(channel, address, kind, status, title, require_mention, prompt)` where `status` is `allowed`, `pending`, or `blocked`.
  - **Group join guard (`my_chat_member` + `leaveChat`):** Keep Telegram's global `Allow Groups` enabled so the owner can add the bot; when `my_chat_member` reports the bot joined a group, auto-allowlist the group (`require_mention = true`) if `From.ID` resolves to the owner (or when the owner speaks directly in an unrecorded group), and immediately call `leaveChat` at **0 LLM tokens** if added by anyone else.
  - **Stranger DM gate at 0 LLM tokens:** Replace LLM stranger interviews and custom multi-role CRM ceremonies with a deterministic entry gate: the first DM from an unknown non-owner records `status = "pending"` and sends one 0-token `Allow / Block` choice card (`said.Theirs`-quoted first message) to the owner in `DUQ_DEFAULT_CHANNEL`. Subsequent messages while `pending` or `blocked` consume 0 LLM tokens; pressing `Allow` sets `status = "allowed"` and queues the conversation in isolated session `"dm:<channel>:<sender>"`.
- **Hard `non-main` capability quarantine & group chat UX:**
  - Any turn with `Session != "main"` runs in `non-main` quarantine: private/host/connector tools (`nest` `bash`, `nodes`, `triggers`, `journal`, `telemetry`, connected MCP/A2A servers, core admin commands) and `"main"` conversation history/memory are physically absent from `req.Tools` and `req.Messages`; only chat-local reply/expressive actions bound to that turn's `Address` are offered.
  - In group sessions (`group:*`), suppress streaming `SendRichMessageDraft` flicker in favor of `SendChatAction("typing")` and final `SendRichMessage` targeted via `ReplyParameters` to the triggering message.
  - When `require_mention` is `true`, unaddressed group messages (neither `@bot` mention, bot command, nor reply to Duq) are held in a bounded per-group passive context window without triggering an LLM call, and prepended as `said.Theirs`-framed room context when Duq is next addressed, alongside any owner-configured per-group `prompt` header.
  - Add an owner-only `manage_chats` tool (`Consequences: false`, wired in `"main"` only) to list allowlisted chats/contacts, toggle `require_mention`, set or clear a group's `prompt`, or change `status` (`allowed` / `blocked`).

## Capabilities

### New Capabilities
- `group-chats`: Multi-session conversation isolation (`main` vs `non-main` threads), zero-token group and DM entry allowlist (`my_chat_member` + `leaveChat` and owner `Allow/Block` cards), hard `non-main` tool/context quarantine, and Telegram group and forum-topic participation.

### Modified Capabilities
- `telegram-text-turn`: Lift the private-only and owner-only wall for allowlisted groups, forum topics (`message_thread_id`), and allowlisted non-owner DMs while preserving `"main"` session semantics for the owner's private chat.
- `owner-identity`: Replace the unconditional stranger text reply on DMs with the zero-token `Allowlist` gate (`pending` -> owner `Allow / Block` card, `blocked` -> silent drop, `allowed` -> isolated `non-main` DM session) and declare `identity.Allowlist` alongside `identity.Identity`.
- `live-answer`: Suppress streaming message drafts in group sessions (`group:*`), using chat typing actions and reply-targeted final messages instead.
- `journal-read`: Extend the `journal` lookback tool with an optional `session` filter and include `session` in turn summaries.

## Impact

- **Stored state**: One new Postgres table `chat_policies` (`channel`, `address`, `kind`, `status`, `title`, `require_mention`, `prompt`, `first_message`, `sender_name`, `updated_at`) for restart-durable group/DM allowlisting and per-group behavior prompts (`A-6`); optional `session` field inside existing `events.data` JSON (`input.received`).
- **Deliberately absent**: No multi-role CRM (`friend`/`alien` tool tiers or LLM stranger interviews); no cross-channel messenger bloat for secondary platforms (WhatsApp/Discord connect via external MCP servers per `A-17`); no mutation of boot-sealed `engine.Request.System` (`prompt-cache` preserved).
- **Affected packages**: `internal/migrations`, `internal/identity`, `internal/identity/postgres`, `internal/identity/identitytest`, `internal/channel`, `internal/channel/channeltest`, `internal/channel/telegram`, `internal/agent`, `.golangci.yaml`, `docs/capabilities.md`.

# Design

## Context

`internal/channel/telegram` already uses `github.com/mymmrac/telego` v1.14.0 (`SendRichMessage`, `SendRichMessageDraft`, `SendPhoto`, `SendDocument`, `SendVoice`, `SendSticker` for `compaction.webm`, `EditMessageText` and `PinChatMessage` for `ProgressReporter`). However, the model can only emit plain Markdown answers and `send_file` uploads, and `telegram.Receive` drops stickers, animations, user reactions, reply/quote provenance, and non-command choice button presses. See `proposal.md` for motivation.

## Goals / Non-Goals

**Goals:**
- Keep `internal/channel` stdlib-only (`A-3`) and every interface at most 5 methods (`A-4`).
- Expose Telegram's rich interactive and visual Bot API surface to the model through one cohesive built-in `chat_action` tool (`Consequences: false`) bound per turn via `context.Context` (same pattern as `send_file` in `internal/agent/media.go`), avoiding legacy 32-tool sprawl.
- Preserve `prompt-cache` invariance (`engine.Request.System` stays boot-sealed and `<= 3600` bytes).
- Store zero new tables or secrets (`A-6`: all turn facts live in `events`).

**Non-Goals:**
- Group chat routing, multi-session isolation, or non-owner allowlisting (delivered in Stage 2 `group-chats`).
- Third-party GIF/meme search engines inside `P-1` (external search servers connect via MCP per `A-17`).
- Cross-channel messenger abstractions for secondary platforms (WhatsApp/Discord connect via two-way MCP connectors).

## Decisions

1. **Three small optional port interfaces in `internal/channel` (`A-4`):**
   - `RichActions` (5 methods):
     - `React(ctx context.Context, address, messageID, emoji string) error`
     - `Edit(ctx context.Context, address, messageID, text string) error`
     - `Pin(ctx context.Context, address, messageID string, unpin bool) error`
     - `SendPoll(ctx context.Context, address string, poll Poll) (string, error)`
     - `SendAction(ctx context.Context, address, action string) error`
   - `StickerSender` (3 methods):
     - `StickerSet(ctx context.Context, name string) ([]Sticker, error)`
     - `SendSticker(ctx context.Context, address, fileID, replyTo string) (string, error)`
     - `SendAnimation(ctx context.Context, address string, anim Attachment, fileID, caption, replyTo string) (string, error)`
   - `ReplySender` (1 method):
     - `SendReply(ctx context.Context, address string, reply Reply) (string, error)` supporting `Text` (Markdown), `ReplyTo` (`message_id`), `Quote` (exact excerpt up to 1024 UTF-16 units), `Choices` (`[]Choice` inline buttons), and `EffectID` (optional private-chat effect).
   - *Alternative rejected:* Adding 10+ methods to `channel.Channel` or `channel.MediaSender` violates `A-4` (`interfacebloat` max 5 methods) and forces `node` channel stubs.

2. **One built-in `chat_action` tool (`internal/agent/rich.go`):**
   - Discriminated by `action` (`"react"`, `"reply"`, `"edit"`, `"pin"`, `"unpin"`, `"poll"`, `"chat_action"`, `"sticker_set"`, `"sticker"`, `"animation"`), validated by `internal/toolschema`.
   - Wired onto the turn `context.Context` in `turns.bindReplySenders` whenever the turn's channel implements any of `RichActions`, `StickerSender`, or `ReplySender`.
   - Compatible with `chosen-silence`: after reacting (`action: "react"`), sending a sticker/GIF, or posting a quoted/button reply via `chat_action`, the model may output `NO_REPLY` so no redundant trailing text bubble is sent.
   - *Alternative rejected:* Separate `telegram_react`, `telegram_edit`, `telegram_pin`, `telegram_poll`, `telegram_sticker`, `telegram_animation` tools bloat every step's non-deferred tool list and waste prompt tokens.

3. **Inbound multimodal stickers, animations, reactions, and reply provenance (`internal/channel/telegram/receive.go`):**
   - `Inbound` gains `MessageID string`, `Reply *ReplyInfo` (`MessageID`, `Sender`, `Text`, `Quote`), `Reaction *ReactionInfo` (`MessageID`, `Emoji`), and `MediaMeta string` (concise bracketed descriptor for sticker `emoji`/`set_name`/`file_id` or animation `file_id`).
   - Static `.webp` stickers download directly into `Inbound.Attachments`; animated `.tgs` and video `.webm` stickers download `Sticker.Thumbnail` (`image/webp` or `image/jpeg`) so multimodal engines inspect the visual frame without failing on `.tgs` Lottie payloads. Animations (`m.Animation`) download `Thumbnail` (or `image/gif` when within `DUQ_MEDIA_MAX_BYTES`).
   - `Receive` subscribes to `"message"`, `"callback_query"`, and `"message_reaction"` in `AllowedUpdates`.
   - `ChoicePress` callbacks whose `ID` is `say:<label>` (emitted by `SendReply` buttons) become normal user-message turns carrying `[button press: <label>]`, whereas `<command>:<arg>` continues invoking core commands (`/engine`).

4. **Spoilers & expandable blockquotes in `SendRichMessage` and `send_file`:**
   - Telegram's `InputRichMessage{Markdown: ...}` natively renders `||spoiler||` and HTML `<blockquote expandable>...</blockquote>` / `<tg-spoiler>...</tg-spoiler>`; `cut.go` keeps code fences intact across splits, and `send_file` / `MediaOptions` adds optional `spoiler` (`HasSpoiler: true` on `SendPhoto`) and `reply_to` (`ReplyParameters`).

## Risks / Trade-offs

- **[Risk] Invalid reaction emoji or missing quoted substring rejected with HTTP 400 by Bot API** → Classify non-429 4xx responses as `channel.ErrRefused` and return a clear `IsError: true` `tools.Result` from `chat_action` so the model can adjust without failing the turn.
- **[Risk] Animated `.tgs` or `.webm` stickers rejected by LLM vision endpoints** → Always extract the static `.webp`/`.jpg` `Thumbnail` for animated/video stickers while passing `file_id`, `set_name`, and `emoji` in bracketed turn metadata.
- **[Risk] Persona byte budget (`MaxAgentBytes = 3600`)** → Add at most one ~140-byte capability-gated line in `internal/persona/persona.go` when `Rich` is true, verified by `persona_test.go`.

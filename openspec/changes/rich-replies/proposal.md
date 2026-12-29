# Proposal

## Why

Duq currently formats Markdown answers in private Telegram chats (`formatted-answers`) and exchanges plain photos and files (`images-and-files`), but cannot use Telegram's conversational and visual Bot API primitives — targeted replies with quote excerpts, emoji reactions, spoilers, expandable blockquotes, edits, pins, polls, chat actions, or inbound and outbound stickers and GIF animations. Delivering `rich-replies` makes Duq's Telegram presence natural, expressive, and visually fluent without introducing the legacy 32-tool sprawl or polluting cross-channel interfaces beyond `A-4`.

## What Changes

- Support rich Telegram formatting and layout primitives in `internal/channel/telegram`: inline and media spoilers (`||...||` and `HasSpoiler`), expandable block quotations (`<blockquote expandable>`), and targeted replies with exact quote excerpts (`ReplyParameters` carrying `MessageID` and `Quote`).
- Enrich `channel.Inbound` and `internal/channel/telegram/receive.go` with inbound message provenance and multimodal social media:
  - Platform `MessageID`, reply/quote context (`ReplyToMessage`, `Quote`, `ForwardOrigin`), and user emoji reaction updates (`message_reaction` in `AllowedUpdates`).
  - Inbound `m.Sticker` (static `.webp` payload or `.tgs`/`.webm` thumbnail) and `m.Animation` (GIF or thumbnail) extracted into multimodal `Attachments` (`dialog.Blob`) alongside structured metadata (`emoji`, `set_name`, `file_id`, `mime_type`) so vision-capable engines see the visual meme/sticker and know its reusable `file_id` and `set_name`.
  - Free-form user `ChoicePress` callbacks from model-sent inline choice buttons delivered as conversational turns when they do not match a core command (`<command>:<arg>`).
- Add small, stdlib-only optional capability interfaces in `internal/channel` (`<= 5` methods each per `A-4`):
  - `RichActions` (`React`, `Edit`, `Pin`, `SendPoll`, `SendAction`)
  - `StickerSender` (`StickerSet`, `SendSticker`, `SendAnimation`)
  - `ReplySender` (`SendReply` for targeted replies, quotes, inline choice buttons, and spoiler media options)
- Expose one compact built-in per-turn `chat_action` tool (`Consequences: false`) in `internal/agent` bound to the active turn's channel and address (mirroring `send_file`), allowing Duq to react with an emoji (and optionally stay silent via `NO_REPLY`), reply with an exact quote or inline buttons, edit or pin a message, post a native poll, inspect a sticker set, or send a sticker, GIF animation, or spoiler meme.

## Capabilities

### New Capabilities
- `rich-replies`: Expressive chat replies and Telegram Bot API primitives — targeted replies and quotes, emoji reactions, inline buttons, polls, edits, pins, chat actions, spoilers, expandable quotations, and multimodal inbound/outbound stickers and GIF animations.

### Modified Capabilities
- `formatted-answers`: Expand `internal/channel/telegram` file duties and sending methods to cover rich interactive calls (`setMessageReaction`, `editMessageText`, `pinChatMessage`, `unpinChatMessage`, `sendPoll`, `sendChatAction`, `getStickerSet`, `sendSticker`, `sendAnimation`) alongside `sendRichMessage`.
- `images-and-files`: Extend `send_file` with optional `spoiler` and `reply_to` parameters for photo/document delivery, and extend `telegram.Receive` to extract inbound sticker and animation frames into `Inbound.Attachments`.
- `persona`: Include a concise capability-gated guidance line in `Compiled.Agent` (staying strictly within `MaxAgentBytes <= 3600`) telling Duq when `chat_action` is wired so reactions, quotes, stickers, and memes are used tastefully without forced mascot behavior.

## Impact

- **Stored state**: None — no new database tables, columns, secrets, or environment variables. Inbound attachments and outbound tool calls are persisted in the existing `events` journal (`A-6`).
- **Deliberately absent**: No multi-tool `telegram_*` sprawl (one compact `chat_action` tool replaces legacy dozens of tools); no third-party sticker/GIF scraping service in the core (`A-17`: external search connects via MCP); no changes to `engine.Request.System` across turns (`prompt-cache` invariance).
- **Affected packages**: `internal/channel`, `internal/channel/channeltest`, `internal/channel/telegram`, `internal/agent`, `internal/persona`, `.golangci.yaml`, `docs/capabilities.md`.

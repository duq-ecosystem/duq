# rich-replies Specification

## Purpose

Enables expressive conversational and visual replies in Telegram — targeted replies with quote excerpts, inline buttons, polls, emoji reactions, message edits, pins, chat actions, spoilers, expandable blockquotes, and multimodal inbound/outbound stickers and GIF animations — through small optional `channel` interfaces and one built-in `chat_action` tool.

## Requirements

### Requirement: Optional expressive channel port interfaces
`internal/channel` SHALL declare optional stdlib-only interfaces with at most five methods each (`A-4`): `RichActions` (`React`, `Edit`, `Pin`, `SendPoll`, `SendAction`), `StickerSender` (`StickerSet`, `SendSticker`, `SendAnimation`), `ReplySender` (`SendReply` carrying Markdown text, optional `ReplyTo`, `Quote`, and `Choices`), and `MessageDeleter` (`Delete`).

#### Scenario: Pipeline: Optional rich interfaces pass channel contract suite
- **GIVEN** `channeltest.Channel` and `telegram.Channel` implementing `RichActions`, `StickerSender`, `ReplySender`, and `MessageDeleter`
- **WHEN** `channeltest.Contract` exercises reaction, edit, pin/unpin, delete, poll, chat action, sticker set lookup, sticker/animation send, and quoted button reply
- **THEN** every call succeeds against valid inputs and classifies non-429 4xx Bot API rejections as `channel.ErrRefused`

### Requirement: Built-in chat_action tool for expressive replies
`internal/agent` SHALL provide a `Consequences: false` `chat_action` tool wired per turn onto channels implementing `RichActions`, `StickerSender`, `ReplySender`, or `MessageDeleter`. It SHALL support `react`, `reply`, `poll`, `chat_action`, `sticker_set`, `sticker`, `animation`, and — permitted solely on owner-initiated turns — `edit`, `pin`, `unpin`, and `delete`, combinable with `NO_REPLY`.

#### Scenario: Pipeline: Model reacts or sends a sticker and withholds redundant text
- **GIVEN** a turn on a channel implementing `RichActions` and `StickerSender`
- **WHEN** the model calls `chat_action` with `{"action":"react","message_id":"42","emoji":"🔥"}` or `{"action":"sticker","file_id":"stk1"}` and replies `NO_REPLY`
- **THEN** the channel records the reaction or sticker once, no trailing text message is sent, and the turn closes with `answer.withheld`

#### Scenario: Pipeline: Model sends quoted reply with inline buttons and edits or pins
- **GIVEN** a turn on a channel implementing `ReplySender`, `RichActions`, and `MessageDeleter`
- **WHEN** the model calls `chat_action` to send a quoted reply with choices, create a poll, edit a sent message, pin/unpin it, and delete a message on an owner turn
- **THEN** each call dispatches to the active turn's channel address, returns the platform `message_id` where applicable, records the deletion, and turns invalid arguments, non-owner moderation calls, or 400 refusals into `IsError: true` tool results without failing the turn

### Requirement: Inbound message IDs, reply quotes, reactions, and free-form button presses
`telegram.Receive` SHALL populate `Inbound.MessageID`, extract `ReplyToMessage`, `Quote`, and `ForwardOrigin` context, subscribe to `message_reaction` updates, and deliver model-created choice button presses (`say:<label>`) as user turns while keeping `<command>:<arg>` presses routed to core commands. `context.go` SHALL surface `[message_id: <id>]` and `said.Theirs`-framed reply/quote metadata to the model.

#### Scenario: Pipeline: Telegram delivers reply quote context, user reaction, and choice press
- **WHEN** the owner replies to an earlier message with a quoted excerpt, reacts with `👍` on message `55`, and taps an inline reply button `say:Ship it`
- **THEN** `telegram.Receive` emits `Inbound` values carrying `MessageID`, the quoted reply metadata, the reaction update on `55`, and the conversational button press, and `context.go` frames external quoted text via `said.Theirs`

### Requirement: Multimodal inbound stickers and GIF animations
When the owner sends a Telegram `Sticker` or `Animation` within `DUQ_MEDIA_MAX_BYTES`, `telegram.Receive` SHALL download a static visual image (`.webp` sticker, static `Thumbnail` for `.tgs`/`.webm` stickers, or GIF/thumbnail for animations) into `Inbound.Attachments` (`dialog.Blob`) and populate sticker/animation metadata (`emoji`, `set_name`, `file_id`, `mime_type`) so multimodal engines see the visual frame and reusable `file_id`.

#### Scenario: Pipeline: Static and animated stickers and GIFs become multimodal turn inputs
- **WHEN** the owner sends a static `.webp` sticker, a `.webm` video sticker with a thumbnail, and an MP4 animation without caption text
- **THEN** `telegram.Receive` populates `Attachments` with the static image frame and metadata (`emoji`, `set_name`, `file_id`), and `agent` runs a normal multimodal turn instead of replying `Only text messages are supported.`

### Requirement: Spoilers and expandable blockquotes in Telegram messages
`internal/channel/telegram` SHALL render inline Markdown spoilers (`||hidden||`), expandable blockquotes (`<blockquote expandable>...</blockquote>`), and photo spoilers (`spoiler: true` via `HasSpoiler` on `SendPhoto`) without exposing raw markup characters.

#### Scenario: Owner receives formatted spoilers, expandable quotes, reactions, and stickers in Telegram
- **GIVEN** the production installation in Telegram
- **WHEN** the owner sends a sticker and asks Duq to react to their message, reply with a quoted excerpt containing a spoiler and an expandable blockquote, and send back an apt sticker
- **THEN** Duq reacts to the message, posts the quoted reply with working spoiler and collapsible quote blocks, and sends the sticker with zero raw markup artifacts

## MODIFIED Requirements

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

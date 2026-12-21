## Why

A text for Telegram is converted twice: its Markdown into a text with Bot API entities, and those into the blocks of
a rich message. The entities are an intermediate form nothing but the approval card and the choices is sent in. The
owner asked to render the Markdown into the blocks directly.

## What Changes

- The Markdown of every text is rendered into the blocks of a rich message directly; the form of a text with
  entities and the code that rebuilt blocks from it leave.
- A long text is split over its blocks, by the rule it is split by today.
- The approval card and a message with choices are sent with `sendRichMessage`, with their buttons, as the answer
  is; a card is cut at the limit of a rich message, 32768 UTF-16 code units, in place of 4096.
- What the owner sees of an answer, a draft, a card and a message with choices stays as it is.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `formatted-answers`: the blocks are made from the Markdown itself.
- `live-answer`: the draft's answer is the blocks of the final message.
- `telegram-text-turn`: the split is stated over marks and blocks; a card is a rich message cut at 32768 units.
- `engine-command`: a message with choices is one `sendRichMessage`.

## Impact

Code: `internal/channel/telegram` only. Stored: nothing. Dependencies: none added or removed. Absent on purpose:
Telegram's own reading of Markdown (the field `markdown` of a rich message), real list, table and heading blocks:
they would change what the owner sees.

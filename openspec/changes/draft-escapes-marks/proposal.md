## Why

While Duq writes an answer, its draft shows a backslash before every comma of the paragraph being written:
`Every morning at six\, Barnaby waddled down the ramp`. The final message has none.

The origin is the set of characters `asWritten` escapes (`internal/channel/telegram/draft.go`, `marks`): every
character of ASCII punctuation, by the rule of CommonMark that a backslash may stand before any of them. Telegram's
rich Markdown is "compatible with GitHub Flavored Markdown where possible"
(<https://core.telegram.org/bots/api#rich-markdown-style>), and here it is not: it shows the backslash before a
comma. The set was taken from the wider standard instead of from the purpose of the escape, which is to keep a
character of the block being written from writing a mark. A comma writes none, so it never needed a backslash.

## What Changes

- The block being written is shown as its characters by escaping only the characters that write a mark of Telegram's
  rich Markdown: `` \ ` ~ * _ = | $ [ ] < & # > + - . ) ``. Every other character, the comma among them, is sent as
  it is. The set is the one constant `marks`; nothing else changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `live-answer`: which characters of the block being written are escaped.

## Requirements of open changes this change builds on

`A draft shows finished blocks as formatting and the block being written as its characters` is added by the change
`send-outcome`, which is on `master` and not archived; this change modifies it as `send-outcome` states it.

## Impact

Code: `internal/channel/telegram/draft.go` (`marks`).

Stored: nothing. Dependencies: none added, none removed.

Deliberately absent:

- No rule by position (a full stop only after a list's number, a `#` only at the start of a line): a draft has no
  rule of its own for a construct, as `send-outcome` decided; a character of the set is escaped wherever it stands.
- No second way to make a character plain (an entity reference beside the backslash).
- No change of the thinking block, of the finished blocks or of the final message.

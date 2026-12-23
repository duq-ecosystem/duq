## Why

The Telegram adapter takes a line for the fence of a code block only when the line begins with three backticks
(`internal/channel/telegram/cut.go`, `fences.take`), and takes every such line for one that opens or closes a block.
Markdown has more fences than that, and models write them: `~~~`, a fence of four backticks around code that holds
three, a fence indented under a list item. For such a block the adapter breaks three requirements in force:

- `formatted-answers`, `Text without marks is shown as written`: lines "outside a fenced code block" get two spaces;
  the lines of the code get them too, so the code the owner copies ends its lines with spaces.
- `telegram-text-turn`, `A split keeps a code block`: a block a cut falls in "SHALL be closed by its fence … and
  opened again"; it is not closed at all, or is closed by three backticks whatever opened it, so the rest of the
  message loses its formatting.
- `live-answer` (`send-outcome`): "nothing the model has not finished SHALL reach Telegram's parser"; an empty line
  inside such a block that is still written ends the "finished" part, and the open fence is sent as Markdown.

And a line of three backticks with words after it inside a block of four closes it for the adapter, though it is a
line of the code.

The origin is one: the reader of a fence was written from one example, not from the rule. Telegram's rich Markdown
is "compatible with GitHub Flavored Markdown where possible"
(<https://core.telegram.org/bots/api#rich-markdown-style>), and GitHub Flavored Markdown takes the fenced code block
of CommonMark as it is.

## What Changes

- `fences.take`, the one reader of a fence, reads a fenced code block by the rule of CommonMark: a fence is at least
  three backticks or at least three tildes after at most three spaces; one of backticks opens a block only when no
  backtick follows it on its line; a block is closed by a fence of the same character, at least as long, with only
  white space after it.
- A block a cut falls in is closed by its own fence and opened again by its opening line. The constant of three
  backticks goes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes: the three named above already say "a fenced code block" and "its fence".

## Impact

Code: `internal/channel/telegram/cut.go` (`fences`, `fenceOf`, `cutMarkdown`, `openBlock`; the constant `fence` goes).
`hardBreaks` (`send.go`) and `asWritten` (`draft.go`) ask `fences` as before and do not change.

Stored: nothing. Dependencies: none added, none removed.

Deliberately absent:

- No parser of Markdown and no library of one: the adapter needs only to know whether a line is code.
- A fence inside a list item whose content is indented by more than three spaces, or inside a quotation, is not
  read: that needs the containers of CommonMark, which a reader of single lines does not follow. Such a block is
  treated as today.

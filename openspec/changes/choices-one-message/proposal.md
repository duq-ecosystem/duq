## Why

A text with choice buttons that is longer than one message is sent as several messages with the buttons under the
last. When a later message fails, the earlier ones stay in the chat without buttons; when all arrive, the owner reads
a menu whose buttons are a screen away from its beginning. It is the defect `card-one-message` removed from an
approval card, left in the other message that carries buttons: that change says, under what is deliberately absent,
"No change of `send` and of `SendChoices`: a text with choice buttons is still sent as `Send` sends it".

The parts come from the scenario `Pipeline: A long text with choices is cut as an answer is` of `architecture`:

> - **WHEN** the Telegram adapter sends choices with a text longer than one rich message
> - **THEN** it sends the text as several rich messages with the choice buttons under the last

The project owner's decision of 22.12 is the opposite: a card or a menu cut into parts is itself the defect. A
message with buttons is one message, always; what does not fit it is cut and the cut is told.

## What Changes

- A text with choices is one message of the channel. `SendChoices` of the port `channel.Choices` promises it; the
  Telegram adapter posts one `sendRichMessage`.
- A text that fits reads as before: the Markdown, its line breaks made hard, with one row of buttons under it.
- A text that does not fit shows its beginning, up to what the message holds, and ends with the paragraph `Text cut
  to fit one message; characters not shown: <n>`. The bound is `richLimit`; no new number.
- The cut of a text shown in part is one function, `fit` of `cut.go`: the rule `card-one-message` wrote inside
  `approvalCard` moves there, and the card and the choices both call it. No second implementation of the cut.
- The loop over messages of `send` is deleted: `send` posts one message, since nothing gives it more.
- The scenario `Pipeline: A long text with choices is cut as an answer is` goes. OpenSpec takes a scenario out of a
  requirement only with the requirement, so `The kinds of an input are one table of the agent` is removed and added
  again, its text and its other scenarios unchanged, as `Every kind of an input is an entry of one table of the
  agent`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-command`: a text with choices is one message, and what the owner reads of a text that does not fit.
- `channel-choice`: `SendChoices` of the port `Choices` sends one message.
- `architecture`: the scenario of a text with choices sent in parts is removed, and its requirement renamed.

## Requirements of open changes this change builds on

- `card-one-message`, `Arguments that do not fit a card are cut with a mark`: the rule of the cut and the words of
  the mark. This change moves the rule into one function and changes nothing a card shows; that requirement is not
  modified.
- `send-outcome`, `The port Channel carries Markdown to Telegram` and `The Telegram adapter has one duty per file`:
  `Send`, `markdown` and "the one `send`" stay as they are named there; `fit` is a part of "the cut of a text" of
  `cut.go`.

## Impact

Code: `internal/channel/telegram/cut.go` (`fit`, `cutMark`), `approval.go` (`approvalCard` calls `fit`),
`choice.go` (`SendChoices`, `textCut`), `send.go` (`send` posts one message; `Send` gives it one).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No second message, file, expandable block or button that shows the rest of the text.
- No limit on the length of a command's reply, and no variable: the bound is the platform's limit of one message.
- No repair of the Markdown at the cut: the cut falls at a UTF-16 code unit, not at a line break, and a text cut
  inside a fenced code block ends with the mark inside that block. A reply of a command longer than a message is not
  expected; the cut exists so that such a reply is still one message with its buttons.
- No change of `Send`: an answer longer than a message is still sent message by message (`send-outcome`), and has no
  buttons.
- No change of the comment of `SendChoices` in `internal/channel/channel.go`: it promises a text with one button per
  choice and names no parts.

## Context

`telegram.approvalCard` returned a slice of rich messages: the first held the heading (the tool's name and its
description) and as much of the arguments as the heading left room for, each further one a pre-formatted block cut by
`cutMarkdown`. `SendApproval` gave the slice to `send`, which posts messages one after another with the buttons
under the last. `Send` of the port states the outcome of a text message by message (`send-outcome`); a card hid
several messages behind one outcome.

## What the Bot API says of the bound

Rich message limits (<https://core.telegram.org/bots/api#rich-message-limits>): the text of one rich message holds
at most 32768 characters. The adapter keeps that number once, as `richLimit` in `send.go`, counted in UTF-16 code
units, which are never fewer than the characters, and cuts an answer by it. The card is measured the same way: the
units of the heading, of the arguments shown and of the last paragraph together.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `channel.Approvals.SendApproval` | Its comment promises one message | D-1 |
| `telegram.SendApproval` | Gives `send` one message | D-1 |
| `telegram.approvalCard` | Returns one rich message; shows the arguments up to the room, then the paragraph of `argumentsCut` | D-2, D-3 |
| `telegram.argumentsCut` | New: the text of the last paragraph of a cut card, a constant of `approval.go` | D-3 |
| `telegram.paragraph` | Returns the block, used for the heading and for the last paragraph | D-2 |
| `telegram.preformatted` | Deleted: the one pre-formatted block is built where it is used | D-2 |

`approval.go` imports `unicode/utf16` of the standard library; nothing else is new. `send`, `cutAt`, `cutMarkdown`
and `SendChoices` are not changed.

## Decisions

- **D-1 A card is one message by the port's promise.** `SendApproval` delivers a card as one message and returns its
  identifier. The outcome of a card is then the outcome of one send: a card that failed left nothing in the chat.
  The value `channel.ApprovalCard` still carries the whole arguments: the limit of a message is the platform's, so
  the adapter decides what fits.

  *Rejected:* the parts of a card crossing the port as an answer's parts do, with an event per part: it keeps the
  defect the owner named, a card that is a dump of the arguments. *Rejected:* deleting the parts already sent when a
  later one fails, and counting them in the notice to the model: both compensate after the fact.

- **D-2 The arguments are shown up to the room.** The room of the arguments is `richLimit` less the units of the
  heading. Arguments that fit are shown whole in one pre-formatted block, as before. Arguments that do not fit are
  shown from their beginning up to the room less the units of the last paragraph, taken for the longest count it can
  hold (the units of the whole arguments); the cut falls at that unit, one earlier when it would fall inside a
  surrogate pair (`whole`, the function the cut of an answer uses). The arguments are compact JSON, one line, so no
  line break is looked for. Room below zero is zero: the card then shows no arguments and is longer than a message.

- **D-3 The mark of a cut.** A cut card ends with a paragraph after the pre-formatted block:
  `Arguments cut to fit one message; characters not shown: <n>`, where `<n>` is the number of Unicode characters of
  the arguments after the cut. It is a paragraph of its own and not text inside the block, so that it is not read
  as a part of the JSON.

  *Rejected:* an ellipsis alone: it does not say how much was left out. *Rejected:* a count of bytes or of UTF-16
  units: the owner reads characters.

## Risks

- The owner approves a call whose arguments the card shows in part. The approved call is the frozen one of
  `approval.requested`, whole; the card says how much it does not show, and the owner can ask Duq for the rest
  before pressing.
- A card whose name and description alone exceed a message is refused by Telegram, as it was before this change for
  a heading longer than a message; the approval is closed as not shown and the model is told Telegram's error.

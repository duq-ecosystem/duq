## Context

`telegram.SendChoices` gave `send` the slice `markdown(text)`, the text cut by `cutMarkdown` into as many rich
messages as it needs, and `send` posted them one after another with the buttons under the last. After
`card-one-message` it was the only caller that could give `send` more than one message: `Send` gives it the one
message of the part asked for, `SendApproval` the one message of a card.

`card-one-message` wrote the cut of a text shown in part inside `approvalCard`: the room, the cut at a UTF-16 code
unit by `whole`, the paragraph that says how many characters are not shown.

## What the Bot API says of the bound

Rich message limits (<https://core.telegram.org/bots/api#rich-message-limits>): the text of one rich message holds
at most 32768 characters. The adapter keeps that number once, as `richLimit` in `send.go`, counted in UTF-16 code
units. A text with choices is measured the same way: the units of the Markdown shown and of the mark together.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `telegram.fit` | New, in `cut.go`: the beginning of a text that a room holds beside its mark, and the mark | D-2 |
| `telegram.cutMark` | New, in `cut.go`: the words every mark ends with, ` cut to fit one message; characters not shown: %d` | D-2 |
| `telegram.argumentsCut` | Is `Arguments` and `cutMark`; the same text as before | D-2 |
| `telegram.textCut` | New, in `choice.go`: a paragraph break, `Text` and `cutMark` | D-3 |
| `telegram.approvalCard` | Calls `fit` for the arguments; shows what it showed | D-2 |
| `telegram.SendChoices` | Gives `send` one rich message: the Markdown `fit` returns, and its mark when there is one | D-1, D-3 |
| `telegram.send` | Takes one rich message and posts it; the loop over messages is deleted | D-1 |
| `telegram.Send` | Gives `send` the one message of the part asked for | D-1 |

`cut.go` imports `fmt` of the standard library; `approval.go` no longer imports `unicode/utf16`. `cutMarkdown`,
`cutAt`, `markdown` and `hardBreaks` are not changed.

## Decisions

- **D-1 A text with choices is one message.** `SendChoices` posts one `sendRichMessage` with the row of buttons under
  it. The outcome is then the outcome of one send: a text with choices that failed left nothing in the chat. With
  that, nothing gives `send` several messages, so `send` takes one.

  *Rejected:* the first part of `cutMarkdown`, as a draft is cut: it says nothing of what is left out.

- **D-2 One function of the cut.** `fit(text, room, mark)` returns `text` whole and no mark when its UTF-16 code
  units are within `room`. Otherwise it returns the beginning of `text` up to `room` less the units of `mark`
  formatted with the longest count it can hold (the units of the whole text), one unit earlier when the cut would
  fall inside a surrogate pair (`whole`), never less than nothing; and `mark` formatted with the number of Unicode
  characters after the cut. It is the rule of `card-one-message`, D-2 and D-3, moved out of `approvalCard`
  unchanged; a card gives it the arguments, the room beside its heading and `argumentsCut`.

- **D-3 The mark of a text with choices.** The text is made Markdown as an answer is (`hardBreaks`), then given to
  `fit` with the room `richLimit` and the mark `textCut`: a paragraph break, then `Text cut to fit one message;
  characters not shown: <n>`. The paragraph break is a part of the mark, so its room is taken with the mark's and a
  text that fits is sent as it is. The count is of the characters of the Markdown sent, its hard line breaks
  included.

## Risks

- A text cut inside a fenced code block or inside an emphasis shows the mark as Telegram renders the unclosed
  Markdown. No command of Duq replies with a text near the limit; the cut keeps such a reply one message.

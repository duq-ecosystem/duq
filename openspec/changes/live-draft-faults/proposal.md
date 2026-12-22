## Why

The scenario `Formatting is shown while it is written` of `live-answer` was run three times on the production
installation, engine `native`, model provider DeepSeek, with `Give me a short list of three fruits in bold.`.

- The first run failed: the owner was sent `Turn failed: the live answer could not be shown: telego:
  sendRichMessageDraft: api: 400 "Bad Request: RICH_MESSAGE_EMPTY"`. The journal holds `turn.started`, then
  `turn.finished` with that error 0.585 s later, then `answer.delivered`, and no `model.replied`.
- In the second and third runs the final message was right, but no draft showed an item of the answer.

The first run is a defect: `richDraft` takes "nothing to show" to be blank text, while Telegram refuses a draft whose
last block opens and holds nothing. A draft of an answer whose last line is, so far, only the marker of a list item
(`1.`, `-`) is sent as an empty list item, Telegram refuses it, and `A failed draft fails the turn` fails the whole
turn. `design.md` names the place and the evidence. The second observation is no defect of the code: the answer of
three short lines is written within a fraction of a second, too short to be watched; the scenario's message becomes
a list of 15 items.

## What Changes

- The Telegram adapter leaves out of a draft the last line of the answer when, outside a fenced code block, it holds
  only block openers of Telegram's rich Markdown and white space, again while the new last line is one, in the same
  pass that leaves out a formatting mark that ends the answer. What remains is drawn as today: the thinking alone, or
  the "Thinking…" placeholder when nothing remains.
- The message of the scenario `Formatting is shown while it is written` is a numbered list of 15 bold items.

The behaviour was the open question of this change; the lead decided it for the owner, as recommended here.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `live-answer`: a requirement is added, a draft shows no block that has only its marker; the message of the
  scenario `Formatting is shown while it is written` of `A draft shows the answer as the final message will`
  changes.

## Requirements of open changes this change builds on

`core-survives`, in flight on `master` with its code merged, modifies `A draft shows the answer as the final message
will` (a single `$` is no mark). This change modifies the same requirement from the text `core-survives` leaves it
in, the `$` sentence and its scenario included, so that either change archived second keeps both.

## Impact

Code: `internal/channel/telegram/draft.go` only (`closeMarks`, and beside it the expression and the function of
`design.md`), and its test `draft_test.go`. No line of `internal/agent`, of an engine adapter or of `telegram.go`
changes; `outbound-lint` changes `telegram.go`, and no file of this change.

Stored: nothing. No table, no event, no secret.

Configuration: nothing.

Dependencies: none added, none removed; `regexp` of the standard library.

Deliberately absent:

- No retry of a refused draft, no skip of a refused draft and no catch of `RICH_MESSAGE_EMPTY`: a draft Telegram
  refuses still fails the turn, as `A failed draft fails the turn` states; the draft that was refused is no longer
  made.
- No second check of emptiness: after the lines are left out, the check `richDraft` already has chooses between the
  rich draft and the placeholder.
- No change of the final message: an answer whose last line is a marker alone is the model's text, and is sent as
  it is.
- No change of what the thinking block shows: the reasoning in the draft is `The thinking is shown in Telegram's
  thinking block`, as stated.
- No change in the native adapter: it reports `reasoning_content` as reasoning and `content` as text, as
  `Every engine adapter reports the message as it is written` states.
- No Markdown parser: a line of openers is matched by one regular expression of the forms the Bot API documents.
- No opener the Bot API does not document: `1)`, `~~~`, a setext underline.

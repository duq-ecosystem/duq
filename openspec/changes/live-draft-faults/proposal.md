## Why

The scenario `Formatting is shown while it is written` of `live-answer` was run three times on the production
installation, engine `native`, model provider DeepSeek, with `Give me a short list of three fruits in bold.`.

- The first run failed: the owner was sent `Turn failed: the live answer could not be shown: telego:
  sendRichMessageDraft: api: 400 "Bad Request: RICH_MESSAGE_EMPTY"`. The journal holds `turn.started`, then
  `turn.finished` with that error 0.585 s later, then `answer.delivered`, and no `model.replied`.
- In the second and third runs the final message was right, but no draft showed an item of the answer.

The first run is a defect: a draft of an answer whose last line is, so far, only the marker of a list item (`1.`,
`-`) is sent to Telegram as an empty list item, Telegram refuses it, and `A failed draft fails the turn` fails the
whole turn. `design.md` names the place and the evidence. The second observation is no defect of the code; it is
told in `design.md` and left to the owner.

## What Changes

- The Telegram adapter leaves out of a draft the last line of the answer when that line holds only the marker of a
  list item, a heading or a quotation, with no text yet, as it already leaves out a formatting mark that ends the
  answer. What remains is drawn as today: the thinking alone, or the "Thinking…" placeholder when nothing remains.

**Open: the owner decides.** `live-answer` does not say what a draft shows while the answer's last line is only
the marker of a block. Its rule `the Markdown of the first message of the final answer as it would be cut if the
answer ended at that point` makes the draft that line, which Telegram refuses; its rule that an open formatting
mark does not fail a draft names only marks inside a paragraph. The behaviour above is the author's recommendation;
no code is written until the owner approves it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `live-answer`: a requirement is added: a draft shows no block that has only its marker.

## Requirements of open changes this change builds on

`core-survives`, in flight on `master`, modifies `A draft shows the answer as the final message will` (a single `$`
is no mark). This change modifies no requirement: the rule is a requirement added beside that one, so the two
changes archive in either order.

## Impact

Code: `internal/channel/telegram/draft.go` only, where the Markdown of a draft is made (`richDraft`,
`closeMarks`), and its test `draft_test.go`. No line of `internal/agent`, of an engine adapter or of
`telegram.go` changes; `outbound-lint` changes `telegram.go`, and no file of this change.

Stored: nothing. No table, no event, no secret.

Configuration: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No retry of a refused draft, no skip of a refused draft and no catch of `RICH_MESSAGE_EMPTY`: a draft Telegram
  refuses still fails the turn, as `A failed draft fails the turn` states; the draft that was refused is no longer
  made.
- No change of the final message: an answer whose last line is a marker alone is the model's text, and is sent as
  it is.
- No change of what the thinking block shows: the reasoning in the draft is `The thinking is shown in Telegram's
  thinking block`, as stated.
- No change in the native adapter: it reports `reasoning_content` as reasoning and `content` as text, as
  `Every engine adapter reports the message as it is written` states.
- No Markdown parser: a line that is only a marker is told by its first characters, as `closeMarks` tells a mark.

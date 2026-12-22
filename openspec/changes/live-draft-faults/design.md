## Context

The code was read on `origin/master` at the commit this change starts from; the production installation ran an
earlier commit of `master` with the same files of the live answer.

**The evidence of the journal.** The three turns of `Give me a short list of three fruits in bold.`:

| Run | `turn.started` → `turn.finished` | Outcome |
|---|---|---|
| 1 | 0.585 s | `the live answer could not be shown: telego: sendRichMessageDraft: api: 400 "Bad Request: RICH_MESSAGE_EMPTY"`, no `model.replied` |
| 2 | 0.821 s | `model.replied`: reasoning of 18 words, text `**Apple**\n**Mango**\n**Fig**` |
| 3 | 0.879 s | `model.replied`: reasoning of 31 words, text `**Apple**\n**Mango**\n**Fig**` |

The reasoning of run 2 begins `The previous turn failed with an error`, and of run 3 `The previous attempt failed
with telego error, then a plain list worked`: after the failure the model wrote its items as bold lines without a
list's markers. Run 1 failed about 0.25 s before runs 2 and 3 ended, where the text of the answer begins.

**What a draft is made of.** `internal/agent/live.go:42` (`draftOf`) gives the channel the answer so far whenever it
has a character that is not white space. `internal/channel/telegram/draft.go:59` (`richDraft`) makes its Markdown:
`hardBreaks`, then `closeMarks`, then the first message of `cutMarkdown`. `closeMarks` (`draft.go:79`) leaves out a
mark that ends the answer (`draft.go:86`), so that `**` alone draws nothing. `draft.go:36` sends the result with
`sendRichMessageDraft` whenever it is not empty, and `live.go:88` turns any error but `channel.ErrDraftLater` into
the failure of the turn (`live.go:73`).

**The cause.** For an answer written as a numbered or bulleted list of bold items, the prefixes the provider streams
make these drafts (read off `richDraft` for every prefix of `1. **Apple**\n2. **Banana**` and of
`- **Apple**\n- **Banana**`):

| Answer so far | Markdown of the draft's answer |
|---|---|
| `1.`, `1. ` | `1.`, `1. ` |
| `1. **` | `1.`: `closeMarks` leaves out the open `**` and what remains is the marker |
| `1. **Apple**\n2. **` | `1. **Apple**  \n2.` |
| `-`, `- `, `- **` | `-`, `- `, `-` |

Each ends in a list item that has its marker and no text. Telegram's Rich Markdown is "compatible with GitHub
Flavored Markdown where possible" (https://core.telegram.org/bots/api#rich-markdown-style), where such a line is an
empty list item; a line of `#` alone is an empty heading and `>` alone an empty quotation. The draft that ends so is
refused with `RICH_MESSAGE_EMPTY`, and the first refused draft fails the turn. The Bot API names no rule of an empty
block; the refusal of an empty list item is verified by the scenario `A list is shown while it is written` on the
production installation (task 3.1).

**Why no draft of runs 2 and 3 showed an item.** No defect of the code was found. The text of the answer, three
short lines, was streamed within the last fraction of a turn of 0.8 s; the drafter sends one draft at a time, each
showing the latest report (`The drafter shows the latest report, one call at a time`), and Telegram animates the
change of a draft. The reasoning in the draft is the thinking block `live-answer` states. The scenario's message
asks for an answer too short to be watched on an engine this fast; its message is the owner's to change.

## Structure

No package, port, table, secret, variable or library is added. One file of working code changes,
`internal/channel/telegram/draft.go`:

| Function | What changes | Decision |
|---|---|---|
| `richDraft` | The answer passes through `closeMarks`, then the new function of D-1, then `cutMarkdown` | D-1 |
| new, beside `closeMarks` | Leaves out the last line of the answer when it is only block markers | D-1 |

Imports: `regexp` of the standard library. The application (`internal/agent`) is unchanged: it knows nothing of a
platform's Markdown (`live-answer is built of these packages`).

## Decisions

- **D-1 A last line that is only the marker of a block is left out of the draft.** After `closeMarks`, when the
  answer does not end inside a fenced code block and its last line, the white space at its ends aside, is made only
  of the markers of a list item (`-`, `*`, `+`, a number of digits followed by `.` or `)`), of a heading (one to six
  `#`) or of a quotation (`>`), each followed by white space or the end of the line, that line is left out with the
  line break and the white space before it. What remains is drawn as today: `richDraft` returns the thinking element
  alone, or nothing, and nothing is the `sendMessageDraft` placeholder. The line comes back in the next draft once
  the model has written its first character of text. The markers are matched by one regular expression of the
  standard library, as the silence marker is (`internal/agent/silence.go`).

  *Rejected:* skipping a draft Telegram refuses with `RICH_MESSAGE_EMPTY`, or retrying it: a guard over the defect,
  forbidden by `AGENTS.md`; the refused draft is the one the code made wrong. *Rejected:* the fix in
  `internal/agent` (`draftOf`): what is an empty block is Telegram's Markdown, which the application does not know.
  *Rejected:* the fix in the native adapter: it reports the reasoning as reasoning and the text as text, as stated;
  the same draft is made from a list streamed by any engine.

## Estimate of working lines

Lines of working Go without comments and blanks; the count before and after goes into the pull request.

| Decision | Added | Removed |
|---|---|---|
| D-1 the expression, the function, its call in `richDraft` | 10 | 1 |

Tests: one table test in `draft_test.go` of the drafts of `Pipeline: A list item that has only its marker is left
out of the draft` and `Pipeline: A draft of a marker alone is the thinking`, about 25 lines.

## Risks

- A line `---` under a paragraph is a rule or a heading's underline, not a list; it is made of `-` markers and is left
  out of the draft until the next line is written. The final message is unchanged.
- A line that is a marker alone inside the answer, not its last line, is the model's text and is drawn as written,
  in the draft and in the final message.

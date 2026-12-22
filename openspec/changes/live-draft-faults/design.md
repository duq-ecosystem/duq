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
block; the refusal of an empty list item is verified by the scenario `A long list is shown while it is written` on the
production installation (task 3.1).

**Why no draft of runs 2 and 3 showed an item.** No defect of the code was found. The text of the answer, three
short lines, was streamed within the last fraction of a turn of 0.8 s; the drafter sends one draft at a time, each
showing the latest report (`The drafter shows the latest report, one call at a time`), and Telegram animates the
change of a draft. The reasoning in the draft is the thinking block `live-answer` states. The scenario's message
asked for an answer too short to be watched on an engine this fast; it becomes a list of 15 items.

## Structure

No package, port, table, secret, variable or library is added. One file of working code changes,
`internal/channel/telegram/draft.go`:

| Name | What changes | Decision |
|---|---|---|
| `closeMarks` | Leaves out the lines of D-1 where it trimmed the white space the answer ends with, before closing the marks and after leaving out a mark that ends the answer; it no longer returns an answer without open marks as it is | D-1 |
| `blockOpeners`, new | The regular expression of a line made only of block openers | D-1 |
| `withoutOpeners`, new | The white space the text ends with, and its last lines of openers outside a fenced code block, left out | D-1 |

`richDraft` is unchanged: its check `thinking == "" && strings.TrimSpace(answer) == ""` chooses the placeholder when
nothing is left. Imports: `regexp` of the standard library. The application (`internal/agent`) is unchanged: it
knows nothing of a platform's Markdown (`live-answer is built of these packages`).

## Decisions

- **D-1 The last lines that only open blocks are left out of the draft, in the pass that leaves out an ending
  mark.** The openers are the forms of the Bot API's "Rich Markdown style"
  (https://core.telegram.org/bots/api#rich-markdown-style), read on `core.telegram.org/bots/api/rich-messages.md`:

  | Opener | Documented as |
  |---|---|
  | `-`, `*`, `+` | `- unordered list item`, `* unordered list item`, `+ unordered list item` |
  | a number and `.` | `1. ordered list item` |
  | a task box after a list marker | `- [ ] task list item`, `- [x] completed task list item` |
  | one to six `#` | `# Heading 1` … `###### Heading 6` |
  | `>`, with or without a space after it | `>Block quotation started` |
  | an opening fence and its language, last on the line | the fence of `python`, and of `math` |

  Nesting is GitHub Flavored Markdown's, with which the rich Markdown is "compatible … where possible": openers
  follow one another on a line in any order, indented by white space (`> - `, `1. > `, `   - `). A list marker and a
  heading's `#` are followed by white space or the end of the line, so that `**`, `#tag` and `-1` are text.

  `closeMarks` trims the white space the answer ends with; it now calls `withoutOpeners` there, which trims it, then,
  while the last line is not inside a fenced code block (an odd number of lines before it begin with the fence) and
  matches `blockOpeners`, leaves that line out with the white space before it. The marks are closed after that, and a
  mark that ends the answer is left out by the same call, so that `1. **` becomes nothing. `openMarks` still reads
  the answer as it came: a dropped line holds no inline mark. A line of the fence that closes a block is inside it,
  and is kept.

  *Rejected:* skipping a draft Telegram refuses with `RICH_MESSAGE_EMPTY`, or retrying it: a guard over the defect,
  forbidden by `AGENTS.md`; the refused draft is the one the code made wrong. *Rejected:* the fix in
  `internal/agent` (`draftOf`): what is an empty block is Telegram's Markdown, which the application does not know.
  *Rejected:* the fix in the native adapter: it reports the reasoning as reasoning and the text as text, as stated;
  the same draft is made from a list streamed by any engine. *Rejected:* a second function after `closeMarks`: the
  ending mark and the ending opener are left out in turn (`1. **`), so one pass serves both.

## Working lines

Lines of `internal/channel/telegram/draft.go` without comments and blanks: 226 before, 236 after (+10: the
expression, `withoutOpeners`, its import; `closeMarks` loses its early return and its two trims). Tests of
`draft_test.go`: 228 before, 291 after; the cases of `closeMarks` are unchanged and pass.

## Risks

- A line `---` or `***` under a paragraph is a rule or a heading's underline in GitHub Flavored Markdown; it is made
  of list markers and is left out of the draft until the next line is written. The final message is unchanged.
- A line that is openers alone inside the answer, not its last line, is the model's text and is drawn as written,
  in the draft and in the final message.
- A draft now ends without the white space the answer ends with; Telegram draws no trailing white space.

## The message of the scenarios of the installation

The scenarios `A long list is shown while it is written` and `Formatting is shown while it is written` first asked
for `Give me a numbered list of 15 fruits, each in bold.`. On the production installation the fault was gone (no
turn failed, nothing was refused), but the model writes those 90 tokens in under half a second, about the round trip
of one draft call, and the drafter has one draft call on its way at a time and is cut by the end of the model call:
a draft with bold items reached the owner in 1 send of 4. The drafter lost nothing it should have sent; the answer
was shorter than a draft. The scenarios now ask for two sentences after each name, an answer of several seconds,
and judge what a draft can show: that one draft holds bold names before the final message.

## Context

`silence.go` held the marker and its rule as OpenClaw's `prepareAgentRunReplyText` has it: the whole answer, else a
leading line, else a trailing line. Each of the three was written apart, and `held`, the rule of the draft, was a
fourth:

| Place | How it read "this line is the marker" |
|---|---|
| The whole answer | `strings.TrimSpace`, then `strings.EqualFold` |
| The first line | `strings.Cut` at `\n`, then `strings.EqualFold` of the line whole, white space and `\r` included |
| The last line | the regular expression `[\r\n]\s*(?i:NO_REPLY)\s*$` |
| The draft, `held` | `strings.TrimLeftFunc`, `strings.ToUpper`, then a prefix of the marker or `strings.TrimSpace` |

`draftOf` asked `shown` and `held` both, so a draft showed what `shown` let through: `NO_REPLY `, a line break and
`Done.` was neither held nor cleaned.

## Structure

No package, port, table, variable or library is added. `internal/agent` imports nothing new, and `silence.go` no
longer imports `regexp`.

| Name | What changes | Decision |
|---|---|---|
| `marker` | New: the one reading of "this line is the marker" | D-1 |
| `visible` | New: the one function that decides what the owner sees of an answer, finished or being written | D-2 |
| `shown` | Asks `visible` for a finished answer; its three readings of the marker go | D-2 |
| `trailingSilence` | Removed with its regular expression | D-2 |
| `held` | Removed | D-3 |
| `draftOf` | Asks `visible` for an answer being written, and nothing else | D-3 |

## Decisions

- **D-1 One reading of a marker line.** `marker(line, unfinished)`: the line with its surrounding white space removed
  (`strings.TrimSpace`) equals the marker ignoring letter case (`strings.EqualFold`). White space is what
  `strings.TrimSpace` and `unicode.IsSpace` read as white space, so a carriage return before the line break is white
  space of the line. With `unfinished`, a line shorter than the marker that is a beginning of it in any letter case,
  the empty line included, is the marker too: the line may still become it.

- **D-2 One function decides what is seen.** `visible(answer, unfinished)`, in this order:

  1. The last non-blank line: the answer without its trailing white space, from its last `\r` or `\n`. When
     `marker(line, unfinished)` holds, the line goes, with the white space before it and all that follows it.
  2. The first non-blank line of what is left: from the first character that is not white space to the first `\n`.
     When `marker(line, false)` holds, the line goes, with the white space before it and its line break; the rest is
     unchanged.
  3. When what is left is empty or white space, nothing is seen: `("", false)`. Otherwise it is seen as it stands.

  An answer without a marker line at either end is returned as the model wrote it, its leading and trailing white
  space included. An answer that is the marker alone is the case of step 1 with nothing before the line. `shown`
  is `visible(answer, false)`: `events.go` calls it by that name and is not touched.

  The first line of step 2 is never read as unfinished: in an answer of one line that line is the last one, and
  step 1 has read it.

  *Rejected:* a function "the line is the marker" called from the three branches of `shown` as they stood, with
  `held` beside it: the draft would still have a rule of its own and could differ from the sent answer again.

- **D-3 The draft asks the same function.** `draftOf` gives `visible(m.Text(), true)` as the draft's text. What
  `held` held back is the first case of step 1: an answer that is empty, a beginning of the marker or the marker with
  white space is one last line that is, or may become, the marker. The same step holds back a last line that begins
  the marker after other text, which the draft showed before: `Here it is.`, a line break and `NO_` shows
  `Here it is.`. A last line that turns out to be other text is shown with the next report.

- **D-4 Both ends of one answer.** Before, a leading marker line was removed and what followed was sent unchanged,
  a trailing marker line included. The owner's decision names the first and the last non-blank line alike, so both
  go from one answer, and an answer of marker lines alone sends nothing.

- **D-5 The middle of an answer is not read.** A marker line that is neither the first non-blank line nor the last
  is text, by the owner's decision. The history of the capability gives no reason to remove it: OpenClaw, whose rule
  this is, removes a leading and a trailing line only, and documents a marker elsewhere as visible text.

## Risks / Trade-offs

- [The model begins the last line of an answer with letters that begin the marker, such as `No`] → the draft shows
  that line with the next report, when it is no longer a beginning of the marker; the sent answer is not affected.
- [An answer begins with two marker lines and goes on, as `NO_REPLY`, `NO_REPLY`, `Done.`] → the second line is the
  middle of the answer and is text, by D-5.

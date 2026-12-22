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
longer imports `regexp` and `unicode`.

| Name | What changes | Decision |
|---|---|---|
| `marker` | New: the one reading of "this line is the marker" | D-1 |
| `visible` | New: the one function that decides what the owner sees of an answer, finished or being written | D-2 |
| `shown` | Removed with its three readings of the marker; `turn.text` of `events.go` asks `visible` | D-2 |
| `trailingSilence` | Removed with its regular expression | D-2 |
| `held` | Removed | D-3 |
| `draftOf` | Asks `visible` for an answer being written, and nothing else | D-3 |

## Decisions

- **D-1 One reading of a marker line.** `marker(line, unfinished)`: the line with its surrounding white space removed
  (`strings.TrimSpace`) equals the marker ignoring letter case (`strings.EqualFold`). White space is what
  `strings.TrimSpace` reads as white space, so a carriage return before the line break is white space of the line.
  With `unfinished`, a line shorter than the marker that is a beginning of it in any letter case, the empty line
  included, is the marker too: the line may still become it.

- **D-2 One function decides what is seen.** `visible(answer, unfinished)` is one pass over the lines of the answer,
  split at `\n`: a line for which `marker` holds is left out, and only the last line is read as unfinished. When a
  line was left out, the lines kept are joined by `\n` and seen without the white space around them
  (`strings.TrimSpace`), so no blank line stands where a marker line stood at an end. When none was, the answer is
  seen as the model wrote it, its leading and trailing white space included. When what is left is empty or white
  space, nothing is seen: `("", false)`. An answer that is the marker alone is an answer of one marker line.

  `shown` is removed: `turn.text` of `events.go` calls `visible(t.answer, false)`.

  *Rejected:* a function "the line is the marker" called from the three branches of `shown` as they stood, with
  `held` beside it: the draft would still have a rule of its own and could differ from the sent answer again.

- **D-3 The draft asks the same function.** `draftOf` gives `visible(m.Text(), true)` as the draft's text. What
  `held` held back is the case of the last line: an answer that is empty, a beginning of the marker or the marker
  with white space is one last line that is, or may become, the marker. The same reading holds back a last line that
  begins the marker after other text, which the draft showed before: `Here it is.`, a line break and `NO_` shows
  `Here it is.`. A last line that turns out to be other text is shown with the next report.

- **D-4 Every marker line of one answer.** Before, a leading marker line was removed and what followed was sent
  unchanged, a trailing marker line included. Now every marker line goes from one answer, and an answer of marker
  lines alone sends nothing.

- **D-5 A marker line in the middle is not shown either.** This departs from OpenClaw, whose rule the capability
  took: OpenClaw removes a leading and a trailing marker line only and shows any other. By the owner's decision of
  22.12 the owner never has to see the marker, so a line that is the marker alone is left out wherever it stands;
  `NO_REPLY`, `NO_REPLY`, `Done.` gives `Done.`, and `a`, `NO_REPLY`, `b` gives `a` and `b`. A marker with
  punctuation, quotes or other text on its line stays text, as in OpenClaw.

## Risks / Trade-offs

- [The model begins the last line of an answer with letters that begin the marker, such as `No`] → the draft shows
  that line with the next report, when it is no longer a beginning of the marker; the sent answer is not affected.
- [The model writes the marker alone on a line as part of what it shows, in a block of code for one] → the line is
  left out, by D-5; a marker with any other character on its line is shown.

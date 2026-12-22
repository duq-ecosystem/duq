## Why

The owner saw `NO_REPLY` above an answer. The owner never has to see the marker at all.

The fact "this line is the marker" had four implementations in `internal/agent/silence.go`, and they disagreed: the
whole answer was compared with its white space removed, the first line was compared whole, the last line went through
a regular expression that tolerated white space, and the draft of a running turn had a rule of its own (`held`). An
answer whose first line was the marker followed by a space, by a carriage return, or preceded by a space or a blank
line reached the owner with the marker, in the draft and in the sent message. The spec had written the asymmetry
down: "exactly" for the first line, "with only white space around it" for the last.

## What Changes

- A line of the model's answer that is `NO_REPLY` in any letter case with only white space around it is never shown
  to the owner, wherever it stands in the answer: first, last or in the middle, in the sent answer and in the draft
  of a running turn. Before, a line in the middle was text, and a leading marker line kept a trailing one.
- An answer of which nothing but white space is left sends nothing: the marker alone, as before, and also marker
  lines alone.
- The draft never shows a last line that is a beginning of the marker, after other text too: it could still become
  the marker line.
- One function of `silence.go`, `visible`, decides what the owner sees of an answer, finished or being written.
  The sent answer (`turn.text` of `events.go`) and the draft (`draftOf`) ask it, so the two cannot differ. Removed:
  `shown` with its comparison of the whole answer and its exact comparison of the first line, the regular
  expression `trailingSilence` of the last line, and the function `held` of the draft.
- Unchanged: a marker with punctuation, quotes or other text on its line is text.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `chosen-silence`: which marker lines are left out of an answer, and the one function that decides it.
- `live-answer`: the draft shows what that function gives for the answer written so far.

## Requirements of open changes this change builds on

None: no open change modifies a requirement of `chosen-silence` or the requirement
`A possible silence marker is held back` of `live-answer`.

## Impact

Code: `internal/agent/silence.go` (`visible`, `marker`), `internal/agent/live.go` (`draftOf`),
`internal/agent/events.go` (the one call of `turn.text`).

Stored: nothing. `model.replied` holds the model's answer as the model wrote it, as before.

Dependencies: none added; `regexp` and `unicode` of the standard library are no longer used by the capability.

Deliberately absent:

- No removal of a marker with punctuation, quotes or other text on its line: the owner receives it as text.
- No other form of the marker, and no change of the system text.
- No change of what is recorded in the journal or given to the model in a later turn.

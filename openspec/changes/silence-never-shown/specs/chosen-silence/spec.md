## MODIFIED Requirements

### Requirement: An answer with other text is sent without its marker line
A marker line is a line of the answer that is `NO_REPLY` in any letter case with only white space around it. The
owner SHALL never be shown a marker line, wherever it stands in the answer: the core SHALL leave out every marker
line and send the rest without the white space around it, or nothing when only white space is left. A marker with
punctuation, quotes or other text on its line SHALL be sent as text, and an answer without a marker line SHALL be
sent as the model wrote it.

#### Scenario: A leading marker line is removed
- **WHEN** the model's answer is `NO_REPLY`, a line break and `Done.`
- **THEN** the owner receives `Done.`

#### Scenario: A marker line above an answer is not shown
- **WHEN** the owner asks the model to answer with the line `NO_REPLY` followed by a space, and `Done.` on the next
  line
- **THEN** the owner receives `Done.`, and the chat shows `NO_REPLY` neither in a draft nor in a message

#### Scenario: A trailing marker line is removed
- **WHEN** the model's answer is `Here it is.`, two line breaks and `no_reply`
- **THEN** the owner receives `Here it is.`

#### Scenario: A marker line in the middle is removed
- **WHEN** the model's answer is the lines `One.`, `NO_REPLY` and `Two.`
- **THEN** the owner receives the lines `One.` and `Two.`

#### Scenario: A marker inside a line is text
- **WHEN** the model's answer is `I could reply NO_REPLY here.`
- **THEN** the owner receives `I could reply NO_REPLY here.`

#### Scenario: A punctuated marker is text
- **WHEN** the model's answer is `NO_REPLY.`
- **THEN** the owner receives `NO_REPLY.`

### Requirement: chosen-silence is built of these packages
The capability SHALL be built in `internal/agent` alone: `silence.go`, which holds the marker and its rule;
`system.md`, the system text with the marker's place; and the delivery of `turns.go`, which closes a silent turn
with `answer.withheld` in place of a send. `live.go` asks the function of `silence.go` that the sent answer is asked
of what a draft shows, and holds no rule of the marker. No other package SHALL name the marker.

#### Scenario: Pipeline: A silent turn of a press is closed as a silent answer is
- **GIVEN** an agent whose owner presses `Approve` on an approval that is not open
- **WHEN** the turn of the press is delivered
- **THEN** the channel is sent nothing and the turn ends with `answer.withheld`, by the same rule as an answer
  `NO_REPLY`

### Requirement: The marker and its rule are in one file
`silence.go` SHALL declare the constant `silence = "NO_REPLY"`, the one place of the marker, and one function,
`visible`, that decides what the owner sees of an answer, finished or being written. The sent answer and the draft
of a running turn SHALL both ask `visible`; `marker` SHALL be the only code that compares a text with the marker.
The word is OpenClaw's `NO_REPLY`; the rule departs from OpenClaw's in that no marker line is shown.

#### Scenario: Pipeline: The rule of the marker by rows
- **WHEN** `visible` is given, as a finished answer, ` no_reply ` with a line break; `NO_REPLY`, a blank line and
  `no_reply`; `NO_REPLY` then a line break and `Done.`; `NO_REPLY`, a space, a line break and `Done.`; `NO_REPLY`, a
  carriage return, a line break and `Done.`; a space, `NO_REPLY`, a line break and `Done.`; a line break, `NO_REPLY`,
  a line break and `Done.`; the lines `NO_REPLY`, `NO_REPLY` and `Done.`; `Here it is.` then two line breaks and
  `no_reply`; the lines `NO_REPLY`, `NO_REPLY x` and `NO_REPLY`; the lines `One.`, `NO_REPLY` and `Two.`;
  `I could reply NO_REPLY here.`; and `NO_REPLY.`
- **THEN** it returns nothing seen for the first two; `Done.` for the next six; `Here it is.`; `NO_REPLY x`; the
  lines `One.` and `Two.`; and the last two unchanged

### Requirement: chosen-silence reads no variable and uses no library
The capability SHALL read no variable: the marker is a constant of the code, not configuration, because the system
text and the rule must name the same word. It SHALL use the standard library only, `strings`; the rule is written by
hand, since no library holds it.

#### Scenario: The marker works on an installation without a variable of it
- **GIVEN** the production installation, whose `.env` holds no variable that names the marker
- **WHEN** the owner sends `Reply with exactly NO_REPLY and nothing else.`
- **THEN** the owner receives no message, and the journal ends that turn with `answer.withheld`

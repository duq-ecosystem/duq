# chosen-silence Specification

## Purpose

The model chooses, for every input of the owner, to answer or to stay silent: an answer that is the marker `NO_REPLY`
sends the owner nothing, and the journal records the silent turn.

## Requirements

### Requirement: An answer that is the marker sends nothing
When the model's whole answer, with its surrounding white space removed, is `NO_REPLY` in any letter case, the core
SHALL send nothing to the channel and SHALL close the turn with `answer.withheld`, and SHALL continue with the next
input.

#### Scenario: An input that needs no answer gets no message
- **GIVEN** a running core
- **WHEN** the owner sends a message that the model answers with `NO_REPLY`, and then the owner sends `second`
- **THEN** the owner receives no message for the first message, and then the answer to `second`

#### Scenario: The marker in any letter case with white space is silence
- **WHEN** the model's answer is ` no_reply ` followed by a line break
- **THEN** the core sends nothing to the channel

#### Scenario: A silent answer needs no channel
- **GIVEN** a journal with a finished turn of the owner's `one` whose `model.replied` is `NO_REPLY`, without
  `answer.delivered`, and a channel whose sends fail
- **WHEN** the core delivers the answers of the journal
- **THEN** it does not stop, and the journal ends with the `answer.withheld` of that turn

### Requirement: An answer with other text is sent without its marker line
An answer that holds `NO_REPLY` together with other text SHALL NOT be silence. When its first line is exactly
`NO_REPLY` in any letter case, the core SHALL send the rest of the answer unchanged. Otherwise, when its last non-blank
line is `NO_REPLY` in any letter case with only white space around it, the core SHALL send the answer before that line.
Any other answer SHALL be sent as the model wrote it, a marker with punctuation, quotes or other text on its line
included.

#### Scenario: A leading marker line is removed
- **WHEN** the model's answer is `NO_REPLY`, a line break and `Done.`
- **THEN** the owner receives `Done.`

#### Scenario: A trailing marker line is removed
- **WHEN** the model's answer is `Here it is.`, two line breaks and `no_reply`
- **THEN** the owner receives `Here it is.`

#### Scenario: A marker inside a line is text
- **WHEN** the model's answer is `I could reply NO_REPLY here.`
- **THEN** the owner receives `I could reply NO_REPLY here.`

#### Scenario: A punctuated marker is text
- **WHEN** the model's answer is `NO_REPLY.`
- **THEN** the owner receives `NO_REPLY.`

### Requirement: A normal answer and a failure are unchanged
An answer without the marker SHALL be sent as before. A failed turn SHALL still send `Turn failed: <cause>`; an
answer of the model with neither text nor a tool call SHALL remain a failure, never silence. A reply that holds tool
calls and no text is no failure and sends nothing, as `engine-isolation` states.

#### Scenario: A normal message gets a normal answer
- **GIVEN** a running core
- **WHEN** the owner sends `What is two plus two?`
- **THEN** the owner receives one message with the model's answer, and the journal ends that turn with
  `answer.delivered`

#### Scenario: An empty answer still fails the turn
- **WHEN** the engine returns an answer without text and without a tool call
- **THEN** the owner receives `Turn failed: the engine returned no text.`

### Requirement: The journal records a silent turn
A turn whose answer is silence SHALL leave, in this order: `input.received`, `turn.started`, `model.replied`,
`turn.finished`, `answer.withheld`. Its `model.replied` SHALL hold the model's answer as the model wrote it, and the
data of `answer.withheld` SHALL be empty.

#### Scenario: Silent turn is recorded
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner sends a message that the model answers with `NO_REPLY`
- **THEN** the table `events` holds five new rows whose types are, by ascending `seq`: `input.received`,
  `turn.started`, `model.replied`, `turn.finished`, `answer.withheld`
- **AND** the data of `model.replied` holds the model's message `NO_REPLY`, and the data of `answer.withheld` is `{}`

### Requirement: Later turns see the chosen silence
The context of every later model call SHALL hold the model's `NO_REPLY` reply of a silent turn after its input, as
the model wrote it, and a silent turn SHALL keep the engine session as an answered turn does.

#### Scenario: The next turn sees the silent turn
- **GIVEN** a journal with a silent turn of the owner's `ok` whose `model.replied` is `NO_REPLY`, closed by
  `answer.withheld`
- **WHEN** the core assembles the context of the next turn
- **THEN** the context holds the user message `ok` followed by the assistant message `NO_REPLY`, and the engine session
  of that `model.replied` is kept

### Requirement: Every input reaches the model, which may answer with the marker
Every input of the owner SHALL reach the model, a command of the messenger included, marked as `start-signal`
states; only the core's own commands do not. The system text of Duq, `internal/agent/system.md`, SHALL be given
whole in every model call with the marker written into it from the one constant, and SHALL tell the model that a
reply of exactly `NO_REPLY` sends its owner no message and that the choice is its own for every input.

#### Scenario: A bare command reaches the model
- **GIVEN** a running core
- **WHEN** the owner sends `/stop`
- **THEN** the journal holds an `input.received` whose message text is `/stop`, followed by the `turn.started` and the
  `model.replied` of its turn

### Requirement: chosen-silence is built of these packages
The capability SHALL be built in `internal/agent` alone: `silence.go`, which holds the marker and its rule;
`system.md`, the system text with the marker's place; and the delivery of `turns.go`, which closes a silent turn
with `answer.withheld` in place of a send. `live.go` asks the same rule what a draft may show. No other package
SHALL name the marker.

#### Scenario: Pipeline: A silent turn of a press is closed as a silent answer is
- **GIVEN** an agent whose owner presses `Approve` on an approval that is not open
- **WHEN** the turn of the press is delivered
- **THEN** the channel is sent nothing and the turn ends with `answer.withheld`, by the same rule as an answer
  `NO_REPLY`

### Requirement: The marker and its rule are in one file
`silence.go` SHALL declare the constant `silence = "NO_REPLY"`, the one place of the marker, and two functions:
`shown`, what the owner is sent for an answer and whether anything is, and `held`, whether an answer being written may still be the marker alone. The rule is OpenClaw's
`NO_REPLY`; no other code compares a text with the marker.

#### Scenario: Pipeline: The rule of the marker by rows
- **WHEN** `shown` is given ` no_reply ` with a line break, `NO_REPLY` then a line break and `Done.`, `Here it is.`
  then two line breaks and `no_reply`, `I could reply NO_REPLY here.`, and `NO_REPLY.`
- **THEN** it returns nothing sent; `Done.`; `Here it is.`; and the last two unchanged

### Requirement: What chosen-silence stores
The capability SHALL store one row `answer.withheld` of the table `events`, which `telegram-text-turn` states, with
the `data` `{}`, in place of `answer.delivered`, and no table of its own: the row closes the turn, so that a restart
does not run or deliver it again. It keeps no secret.

#### Scenario: Pipeline: A silent turn is closed after a restart
- **GIVEN** a journal with a turn of the owner's `ok` that ends with `answer.withheld`
- **WHEN** the agent starts and runs
- **THEN** the engine is not called and the channel is sent nothing

### Requirement: chosen-silence reads no variable and uses no library
The capability SHALL read no variable: the marker is a constant of the code, not configuration, because the system
text and the rule must name the same word. It SHALL use the standard library only, `regexp`, `strings` and `unicode`; the rule
is written by hand, twenty lines, since no library holds it.

#### Scenario: The marker works on an installation without a variable of it
- **GIVEN** the production installation, whose `.env` holds no variable that names the marker
- **WHEN** the owner sends `Reply with exactly NO_REPLY and nothing else.`
- **THEN** the owner receives no message, and the journal ends that turn with `answer.withheld`

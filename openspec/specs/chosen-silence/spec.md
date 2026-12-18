# chosen-silence Specification

## Purpose

The model chooses, for every input of the owner, to answer or to stay silent: an answer that is the marker `NO_REPLY`
sends the owner nothing, and the journal records the silent turn.

## Requirements

### Requirement: Every input reaches the model, which may choose silence
Every input of the owner SHALL reach the model, every command of the messenger included, marked as `start-signal`
states. The system text of Duq SHALL tell the model that a message preceded by `[command /<name>]` was sent as a
command of the messenger, that when an input needs no answer it may reply with exactly `NO_REPLY` and nothing else,
that its owner then gets no message, and that the choice is its own for every input.

#### Scenario: A bare command reaches the model
- **GIVEN** a running core
- **WHEN** the owner sends `/stop`
- **THEN** the journal holds an `input.received` whose message text is `/stop`, followed by the `turn.started` and the
  `model.replied` of its turn

#### Scenario: The system text names the marker
- **WHEN** the core makes a model call of a turn
- **THEN** the system text of the call contains `NO_REPLY` and says that a reply of exactly it sends the owner no
  message

#### Scenario: The system text names the command's mark
- **WHEN** the core makes a model call of a turn
- **THEN** the system text of the call contains `[command /` and says that such a message was sent as a command of the
  messenger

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
An answer without the marker SHALL be sent as before. A failed turn SHALL still send `Turn failed: <cause>`; an empty
answer of the model SHALL remain a failure, never silence.

#### Scenario: A normal message gets a normal answer
- **GIVEN** a running core
- **WHEN** the owner sends `What is two plus two?`
- **THEN** the owner receives one message with the model's answer, and the journal ends that turn with
  `answer.delivered`

#### Scenario: An empty answer still fails the turn
- **WHEN** the engine returns an answer without text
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

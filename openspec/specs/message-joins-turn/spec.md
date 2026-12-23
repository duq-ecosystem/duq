# message-joins-turn Specification

## Purpose

A message the owner sends while Duq answers an earlier one is taken into that work: the model reads it at its next call, and
one answer covers everything sent. A message the model did not read is answered on its own, and none is lost or answered twice.

## Requirements

### Requirement: A message sent while a turn runs joins it
While the model answers a turn, the core SHALL offer the engine the owner's messages that wait behind it and those that
arrive, in the order of the journal, each read at the next model call. A message the model read SHALL be a part of the
running turn: it starts no turn, and the turn's one answer answers it. A message the model did not read SHALL be a turn
of its own, after the running one. Any turn that calls the model SHALL take messages; the call that compacts the context
SHALL take none.

#### Scenario: A correction sent during the work is followed
- **GIVEN** the production installation on each engine in turn
- **WHEN** the owner asks for something that takes several calls of tools and, while it runs, writes a correction
- **THEN** the owner receives one answer, which follows the correction, and the table `events` holds `turn.joined`

#### Scenario: Three messages sent quickly are all answered
- **GIVEN** the production installation on each engine in turn
- **WHEN** the owner sends three messages, one right after another
- **THEN** the answers cover all three, and none is answered twice

#### Scenario: Pipeline: A message sent during a step joins its turn
- **GIVEN** an agent whose engine runs a step of the owner's `one`
- **WHEN** the owner sends `two` and the engine reports that the model read it
- **THEN** the engine is called once, the owner is sent one answer, and the journal holds `turn.joined` of `two` and no
  `turn.started` of it

#### Scenario: Pipeline: The next call holds the joined message before the answer
- **GIVEN** a turn of `one` that `two` joined
- **WHEN** the owner sends `three`
- **THEN** the engine is given `one`, `two`, the answer and `three`, in this order, in the session of the answer

#### Scenario: Pipeline: A message the model did not read is the next turn
- **GIVEN** an engine that takes `two` during the step of `one` and reports that the model read none
- **WHEN** the step ends
- **THEN** `two` is run as its own turn, and each of the two is answered once

#### Scenario: Pipeline: An engine that reports more messages than it was offered fails the step
- **WHEN** an engine that was offered no message replies that the model read one
- **THEN** the turn fails with an error that says so

### Requirement: Nothing overtakes what stands before a message
Only a message of the channel and the address of the running turn SHALL join it. The first input behind the turn that
cannot join SHALL hold back every one after it: a command, a press on a button, a notice, a message of another place, and
a message with which the context would be more than one request of the engine carries. No message SHALL join while an
approval waits for the owner, of an earlier turn or of the running step: it closes the approval as a turn of its own.

#### Scenario: Pipeline: A command is a barrier
- **GIVEN** an agent whose engine runs a step of `one`
- **WHEN** the owner sends `two`, `/probe` and `three`
- **THEN** `two` joins, `/probe` runs after the answer, and `three` is a turn after it

#### Scenario: Pipeline: A message after the request of an approval closes the card
- **GIVEN** a step of `one` that has asked for an approval
- **WHEN** the owner sends `two` during it
- **THEN** `two` is a turn of its own, and the approval is decided as unanswered

#### Scenario: Pipeline: A message does not join while an earlier card is open
- **GIVEN** an open approval of an earlier turn, and a running turn of a notice
- **WHEN** the owner sends `two`
- **THEN** `two` is a turn of its own, and the approval is decided as unanswered

#### Scenario: Pipeline: A message that does not fit is a turn of its own
- **GIVEN** a step of `one` whose context holds no more than one request of the engine carries
- **WHEN** the owner sends `two`
- **THEN** `two` is a turn of its own, before which the context is compacted

#### Scenario: Pipeline: A message of another place does not join
- **WHEN** a message of another address arrives during a step
- **THEN** it is a turn of its own, answered at its address

### Requirement: The journal records which turn took a message
For each message the model read, the core SHALL append `turn.joined` to the turn of that message, with
`{"into":<seq of the turn that took it>}`, in the one append of the step's outcome and before `model.replied`. The event
SHALL close the message's turn with no answer owed, and put the message, as the model sees it, into the context as a part
of the turn that took it.

#### Scenario: Pipeline: The outcome of a step and its joined messages are appended together
- **WHEN** a step of `one` that `two` joined ends
- **THEN** one append holds `turn.joined` of `two`, then `model.replied` and `turn.finished` of `one`

#### Scenario: Pipeline: A journal with a joined message is read at a start
- **GIVEN** a journal with an answered turn that `two` joined
- **WHEN** an agent starts on it
- **THEN** it runs no turn

#### Scenario: Pipeline: A summary takes a turn and its joined messages together
- **WHEN** the context is compacted through a turn that `two` joined
- **THEN** the context after it holds neither the turn's message nor `two`

### Requirement: A step that does not end leaves its messages in the journal
A step that fails, that the core's stop cuts or that the stop of the engine's service cuts SHALL leave every message it
was offered as an open turn, in its order. A turn that failed SHALL be reported as before, and its messages run after it;
a turn that was cut SHALL be taken again and be offered them again.

#### Scenario: A restart during a turn that took a message loses nothing
- **GIVEN** the production installation on each engine in turn, whose owner has sent a message that takes tools and a second
  one during it
- **WHEN** `docker compose restart duq` is run before the answer
- **THEN** the owner receives an answer to both once the core is healthy, and none of them twice

#### Scenario: Pipeline: A failed step leaves the message it took as the next turn
- **WHEN** a step of `one` fails after it took `two`
- **THEN** the owner is sent `Turn failed:` with the cause, and `two` is run and answered

#### Scenario: Pipeline: A cut step offers its messages again
- **WHEN** a step of `one` that took `two` is cut, by the core's stop or by the stop of the engine's service
- **THEN** `one` is run again, `two` is offered again, and each is answered once

### Requirement: The tool `journal` tells which turn took a message
The tool `journal` SHALL list the turn of a message that joined another with the `outcome` `joined` and, as `into`, the
sequence number of the turn that took it. No other turn SHALL have `into`.

#### Scenario: Pipeline: The tool journal tells a joined message from an open one
- **GIVEN** a journal in which `two` joined the turn of `one`
- **WHEN** `journal` lists the turns
- **THEN** the turn of `two` has the outcome `joined` and the turn of `one` as `into`

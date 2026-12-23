## MODIFIED Requirements

### Requirement: Commands and turns run in the order they were sent
A command SHALL be a turn of the journal: the runner SHALL run it when its turn is the first open one, one at a time,
in place of a model call, and end it with the events of a turn: `turn.started` and `turn.finished`, appended together
when the command returned, and `answer.withheld`. A command sent during a turn SHALL run after that turn's answer, and a
message sent after the command SHALL NOT join that turn; a message sent while a command runs SHALL be answered after it. The application SHALL start no goroutine and have no
type of event for a command.

#### Scenario: A command sent during a turn answers after the turn
- **GIVEN** the production installation
- **WHEN** the owner sends a message whose answer takes the model a while, and at once `/connectors`
- **THEN** the owner receives the answer to the message and then the list of the connectors

#### Scenario: Pipeline: A command waits for the turn before it, and the turn after it for the command
- **GIVEN** the agent running with the recording command `probe` and an engine that waits until the test lets it
  answer
- **WHEN** the channel hands over the owner's `one`, then `/probe`, then a press on the choice `probe:x`, then
  `two`, and the engine is let answer
- **THEN** `probe` is not called while the engine waits, and the channel is sent the answer to `one`, the two
  replies of `probe` in the order of the calls, and the answer to `two`, in this order

#### Scenario: Pipeline: A command leaves the events of a turn
- **GIVEN** the agent running with the recording command `probe`
- **WHEN** the channel hands over the owner's `/probe`
- **THEN** the journal holds of it `input.received`, `turn.started`, `turn.finished` and `answer.withheld`, in this
  order, and no other event

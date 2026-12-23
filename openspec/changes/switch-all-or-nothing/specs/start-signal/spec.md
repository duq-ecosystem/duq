## MODIFIED Requirements

### Requirement: Commands and turns run in the order they were sent

A command SHALL be a turn of the journal: the runner SHALL append `turn.started` before running the command, run it
when its turn is the first open one, one at a time, in place of a model call, and end it with `turn.finished` (and any
`fault.noted`) and `answer.withheld`. A command sent during a turn SHALL run after that turn's answer; a message sent
while a command runs SHALL be answered after it.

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

### Requirement: The core's stop ends a running command

A command SHALL run in the context of the runner. When the core stops, the command that runs SHALL have its context
ended, nothing more SHALL be appended for it or for a command behind it, and `Run` of the agent SHALL return nil. An
error the command then returns SHALL be neither logged as an error nor told to the owner: the core that starts runs the
command again.

#### Scenario: Pipeline: A stop ends the running command and leaves it without an end
- **GIVEN** the agent running with the command `probe`, which waits for the end of its context and returns its
  error
- **WHEN** the channel hands over the owner's `/probe` twice, with the identifiers `7` and `8`, and the context of
  the run ends
- **THEN** `Run` returns nil, `probe` was called once, and the journal holds of the two commands two
  `input.received` and one `turn.started` of the first, and no `turn.finished`

#### Scenario: Pipeline: A command the stop made fail is neither logged nor told
- **GIVEN** the agent running with the command `probe`, which waits for the end of its context and returns its
  error
- **WHEN** the channel hands over the owner's `/probe`, and the context of the run ends
- **THEN** `Run` returns nil, the log holds no line of the level `ERROR`, and the channel is asked to send nothing

### Requirement: A command the core's end cut short is run again

A core that starts SHALL run every command whose turn the journal holds open, in the journal's order, with the words
the journal keeps. A call whose turn already holds `turn.started` SHALL be given `Again` true, and one queued behind
it `Again` false; neither SHALL clear the engine session. An open turn of a command the core does not have SHALL stop
the start.

#### Scenario: A command cut short by a restart is answered after it
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect` with the address of a server that answers nothing, and
  `docker compose restart duq` is run before the reply
- **THEN** once the core is healthy the owner receives the reply to `/connect` once, and is not told to send the
  command again

#### Scenario: Pipeline: A command the stop cut short is run by the next core with its words
- **GIVEN** a journal in memory, and an agent on it whose command `probe` waits for the end of its context
- **WHEN** the channel hands over the owner's `/probe one` and `/probe two`, the context of the run ends, and a
  second agent starts and runs on the same journal with a recording command `probe`
- **THEN** the second `probe` is called twice, with `one` (`Again` true) and then with `two` (`Again` false), its two
  replies are sent, and a third agent on the same journal calls no command and sends nothing

#### Scenario: Pipeline: A command cut short does not clear the engine session
- **GIVEN** a journal with a model reply holding an engine session and an open command turn with `turn.started`
- **WHEN** an agent starts, finishes the command, and then runs a message turn
- **THEN** the engine call of the message turn carries the prior engine session

#### Scenario: Pipeline: A cut command the core no longer has stops the start
- **GIVEN** a journal that holds an `input.received` of the kind `command` of the command `gone` with the origin
  `example:7` and nothing after it
- **WHEN** an agent without the command `gone` is started on it
- **THEN** `Start` returns `turn example:7 names the command "gone", which the core does not have`, and nothing is
  sent

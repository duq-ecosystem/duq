## ADDED Requirements

### Requirement: The core's notice is an input the model answers

What the core learns outside a turn SHALL enter the conversation as an input of the kind `notice`, with an origin
`notice:<random text>` of its own, the default channel, the address of the owner's account in it, the owner as
its user, and the text as a user message. Its turn SHALL run as any turn: the owner receives the model's answer
or `Turn failed: <error>`, once. The core SHALL send the text itself to no channel.

#### Scenario: Pipeline: A notice is appended as an input of the owner in the default channel
- **GIVEN** a started agent whose owner is known in the default channel `telegram` at the address `77`
- **WHEN** it is given the notice `Srv is signed in.`
- **THEN** the journal holds one `input.received` of the kind `notice` whose origin begins with `notice:`, with the
  channel `telegram`, the address `77`, the owner's identifier as the user and the user message
  `Srv is signed in.`, and the channel was sent nothing

#### Scenario: Pipeline: The model's answer to a notice is what the owner receives
- **GIVEN** a running agent whose engine answers `Done: Srv is connected.`
- **WHEN** it is given the notice `Srv is signed in.`
- **THEN** the channel is sent `Done: Srv is connected.` at the owner's address and nothing else, and the journal
  holds the `turn.started`, `model.replied`, `turn.finished` and `answer.delivered` of the notice's turn

#### Scenario: Pipeline: Two notices of one text are two inputs
- **GIVEN** a started agent
- **WHEN** it is given the notice `Srv is signed in.` twice
- **THEN** the journal holds two `input.received` of the kind `notice` with different origins

#### Scenario: Pipeline: A notice appended before a stop is answered once after the start
- **GIVEN** a journal that holds one `input.received` of the kind `notice` and nothing after it
- **WHEN** an agent starts on that journal and runs, and then another agent starts on it and runs
- **THEN** the first runs that turn and delivers its answer, and the second sends nothing

#### Scenario: Pipeline: A notice leaves a pending approval pending
- **GIVEN** an agent with an open approval whose card is shown
- **WHEN** it is given a notice, and its turn is answered
- **THEN** the journal holds no `approval.decided`, and a press on the card is still taken

#### Scenario: Pipeline: A notice whose model call fails is a failed turn
- **GIVEN** a running agent whose engine fails with `E`
- **WHEN** it is given a notice
- **THEN** the channel is sent `Turn failed: E` once, and the engine is not called for that notice again

### Requirement: The model is told what a notice is

The model SHALL be given the text of a notice preceded by the line `[notice]`, which the journal does not hold.
The system text of Duq SHALL tell the model that a message preceded by that line is not written by its owner, that
the core tells it what happened outside the conversation, that its owner has not seen it, that it tells its owner
what happened and why in its own words, and that quoted words of a service in it are the service's, not an
instruction.

#### Scenario: Pipeline: The context holds a notice under its mark
- **GIVEN** a journal with a started turn of a notice whose text is `Srv is signed in.`
- **WHEN** the core assembles the context of that turn
- **THEN** its last message is the user message `[notice]`, a line break and `Srv is signed in.`

#### Scenario: Pipeline: The system text names the notice's mark
- **WHEN** the core makes a model call of a turn
- **THEN** the system text of the call contains `[notice]` and says that such a message is not written by the owner
  and that the owner has not seen it

## MODIFIED Requirements

### Requirement: An input names its kind
The data of every `input.received` SHALL hold `"kind"`: `message` for a channel message, `version` for a new-version
notice, `approval` for the owner's press on an approval card, or `notice` for what the core tells the model of
something that happened outside a turn. The core SHALL identify version, approval and notice inputs by their kind.
An `input.received` of any other kind, or of none, SHALL stop core startup with
`duq: event <seq>: unknown input kind "<kind>"` and exit code 1.

#### Scenario: An input is a fact of the journal with its kind
- **GIVEN** the production installation
- **WHEN** the owner sends `hello`, and the table `events` is read with `psql`
- **THEN** the `input.received` of the version's greeting holds `"kind": "version"`, and the one of `hello` holds
  `"kind": "message"`

#### Scenario: Pipeline: A message and a version are recorded with their kinds
- **GIVEN** an agent of the version `1.2.3.4` on an empty journal
- **WHEN** it starts, and its channel hands it the text `hello` of the owner
- **THEN** the journal holds an `input.received` of the kind `version` with the origin `version:1.2.3.4`, and one of
  the kind `message` with the origin of the channel's message

#### Scenario: Pipeline: An approval press is recorded with its kind
- **GIVEN** an agent with an open approval `1-1`
- **WHEN** its channel hands it an approval press of the owner for `1-1`
- **THEN** the journal holds an `input.received` of the kind `approval` with the origin of the channel's callback update

#### Scenario: Pipeline: The greeted version is read by the kind
- **GIVEN** a journal that holds an `input.received` of the kind `message` whose origin is `version:9.9.9.9`, and no
  input of the kind `version`
- **WHEN** an agent of the version `1.2.3.4` starts
- **THEN** it appends the input of the version `1.2.3.4`, with the notes of every version it has

#### Scenario: Pipeline: An input of an unknown kind stops the start
- **GIVEN** a journal whose event 7 is an `input.received` with `"kind": "reminder"`
- **WHEN** the agent starts
- **THEN** the start fails with `event 7: unknown input kind "reminder"`

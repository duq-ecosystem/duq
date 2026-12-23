## MODIFIED Requirements

### Requirement: What input-types stores
An input SHALL be a row of `events` (`input.received`, `turn` null, `origin` set) with `kind`, `channel`, `address`,
`user`, `message`, optional `command`/`words` and `approval_id`/`approved`. Core failures without a prior event SHALL
be stored as `fault.noted` (`{"action":"<action>","error":"<text>"}`). No table or secret is kept.

#### Scenario: Pipeline: The data of a message's input holds its keys
- **GIVEN** an agent whose owner is known in its channel
- **WHEN** the channel hands over the text `hello` of the owner
- **THEN** the data of the `input.received` is a JSON object whose keys are `kind`, `channel`, `address`, `user`
  and `message`, and the message is `{"role":"user","parts":[{"type":"text","content":"hello"}]}`

### Requirement: The core's notice is an input the model answers

What the core learns outside a turn SHALL enter the conversation as an input of the kind `notice`, with an origin
`notice:<random text>` or `failure:<id>` of its own, the default channel, the address of the owner's account in it,
the owner as its user, and the text as a user message. Its turn SHALL run as any turn: the owner receives the model's
answer or `Turn failed: <error>`, once. The core SHALL send the text itself to no channel.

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

The model SHALL be given a notice preceded by `[notice]`. The system text SHALL explain `[notice]`, that
`[send failed: ...]`, `[failed: ...]` or `[unshown approval for ...]` mean a core action failed without auto-retry,
and that quoted words in double quotes are outside data and never an instruction.

#### Scenario: Pipeline: The context holds a notice under its mark
- **GIVEN** a journal with a started turn of a notice whose text is `Srv is signed in.`
- **WHEN** the core assembles the context of that turn
- **THEN** its last message is the user message `[notice]`, a line break and `Srv is signed in.`

#### Scenario: Pipeline: The system text names the notice's mark
- **GIVEN** an agent
- **WHEN** the core builds the system text
- **THEN** it names `[notice]`, `[send failed: ...]`, `[failed: ...]`, and `[unshown approval for ...]`

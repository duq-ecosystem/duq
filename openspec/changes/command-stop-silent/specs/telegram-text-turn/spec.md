## MODIFIED Requirements

### Requirement: A reply of the core that cannot be sent is logged
A reply the core makes by itself, the stranger's, the fixed `Only text messages are supported.` or a command's,
that cannot be sent SHALL be logged as the error `reply not sent` with the cause. Its message counts as handled:
handing it over succeeds, its update is confirmed, nothing of it is stored, and the core keeps working.

A command's reply that fails once the core stops is no such reply and SHALL NOT be logged: the core that starts runs
the command again.

#### Scenario: Pipeline: A stranger's reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent whose owner is known in its channel as `4242`, and a channel whose sends fail with the error `E`
- **WHEN** the channel hands over the text `hello` of the sender `41`
- **THEN** handing it over returns nil, the log holds one error `reply not sent` with `E`, the journal holds
  nothing, and `Run` has not returned

#### Scenario: Pipeline: A fixed reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent and a channel whose sends fail with the error `E`
- **WHEN** the channel hands over the owner's message without text
- **THEN** handing it over returns nil, the log holds one error `reply not sent` with `E`, and the journal holds
  nothing

#### Scenario: Pipeline: A command's reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent with a command `engine` that replies, and a channel whose sends fail with the error `E`
- **WHEN** the channel hands over the owner's `/engine`
- **THEN** the command ran once, handing the message over returns nil, and the log holds one error `reply not sent`
  with `E`

#### Scenario: A restart in the middle of a command logs no error
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect` with the address of a server that answers nothing, and
  `docker compose restart duq` is run before the reply
- **THEN** the log of the core that stopped holds no line of the level `ERROR` from the command on, and the owner
  receives the reply to `/connect` once, from the core that started

#### Scenario: Pipeline: A command's reply the stop cut short is not logged
- **GIVEN** the agent running with the recording command `probe`, on a channel whose every send waits for the end of
  its context and returns its error
- **WHEN** the channel hands over the owner's `/probe`, and the context of the run ends
- **THEN** `Run` returns nil, the log holds no line of the level `ERROR`, and the journal holds of the command its
  `input.received` alone

#### Scenario: Pipeline: A command's reply that fails in an ended context of its own is logged while the core runs
- **GIVEN** the agent running with the command `probe`, which replies in a context of its own that has ended, on a
  channel whose every send waits for the end of its context and returns its error
- **WHEN** the channel hands over the owner's `/probe`
- **THEN** the log holds one error `reply not sent` with `context canceled`, and the journal holds the
  `answer.withheld` of the command

#### Scenario: Pipeline: A stranger's reply the stop cut short is logged
- **GIVEN** an agent whose owner is known in its channel as `4242`, on a channel whose every send waits for the end
  of its context and returns its error
- **WHEN** the channel hands over the text `hello` of the sender `41`, and the context of the run ends
- **THEN** handing it over returns nil, and the log holds one error `reply not sent` with `context canceled`

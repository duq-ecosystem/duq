## MODIFIED Requirements

### Requirement: A failure of a command is told and ends nothing

When `Run` of a command returns an error while the core runs, the runner SHALL log the error `command failed` with
`request_id`, the call's origin, `command` and `error`, SHALL reply `/<name> failed: <the error's text>` to the
address of the call, SHALL end the turn of the command as it ends one that returned without an error, and SHALL go
on. An error of a command, whatever it is, `context.Canceled` included, SHALL be the error of neither the runner nor
the reception, and SHALL NOT be the failure of a turn the model is told of. A reply the channel did not take while
the core runs SHALL be logged and not sent again.

#### Scenario: Pipeline: A command that fails is told, and the next one runs
- **GIVEN** the agent running with the command `probe`, whose `Run` returns the error `E` once
- **WHEN** the channel hands over the owner's `/probe` with the identifier `7`, then `/probe` again
- **THEN** both are handed over with nil, the channel is sent `/probe failed: E` and then the reply of the second
  call, the journal holds two `turn.finished` without an error, and the log holds one `command failed` with the
  request `example:7` and the command `probe`

#### Scenario: Pipeline: A command that returns a cancelled context of its own leaves the core running
- **GIVEN** the agent running with the command `probe`, whose `Run` returns an error that is `context.Canceled`
  while the core's context lives
- **WHEN** the channel hands over the owner's `/probe`, then the owner's `hello`
- **THEN** `Run` of the agent has not returned, the channel is sent `/probe failed: context canceled`, and `hello`
  is answered

#### Scenario: Pipeline: A reply the channel does not take ends the command
- **GIVEN** the agent running with the recording command `probe`, on a channel whose next send fails
- **WHEN** the channel hands over the owner's `/probe`, then the owner's `hello`
- **THEN** the channel was asked to send the reply of `probe` once, the journal holds the `answer.withheld` of the
  command, and `hello` is answered

### Requirement: The core's stop ends a running command

A command SHALL run in the context of the runner. When the core stops, the command that runs SHALL have its
context ended, nothing SHALL be appended for it or for a command behind it, and `Run` of the agent SHALL return
nil. An error the command then returns SHALL be neither logged as an error nor told to the owner: the core that
starts runs the command again.

#### Scenario: Pipeline: A stop ends the running command and leaves it without an end
- **GIVEN** the agent running with the command `probe`, which waits for the end of its context and returns its
  error
- **WHEN** the channel hands over the owner's `/probe` twice, with the identifiers `7` and `8`, and the context of
  the run ends
- **THEN** `Run` returns nil, `probe` was called once, and the journal holds of the two commands two
  `input.received` and no other event

#### Scenario: Pipeline: A command the stop made fail is neither logged nor told
- **GIVEN** the agent running with the command `probe`, which waits for the end of its context and returns its
  error
- **WHEN** the channel hands over the owner's `/probe`, and the context of the run ends
- **THEN** `Run` returns nil, the log holds no line of the level `ERROR`, and the channel is asked to send nothing

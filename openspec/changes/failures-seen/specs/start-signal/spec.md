## MODIFIED Requirements

### Requirement: A command is no input of the model

The turn of a command SHALL close no approval, start no draft, call no engine and add nothing to the context of
the model, except when the command or its reply fails (`fault.noted`). An approval pending when a command comes SHALL
stay pending, and its press SHALL be taken as before.

#### Scenario: Pipeline: A command leaves a pending approval pending
- **GIVEN** the agent running with the recording command `probe`, and a turn that requested an approval whose card
  is shown
- **WHEN** the channel hands over the owner's `/probe`, then the owner's press that approves the card
- **THEN** the journal holds no `approval.decided` before the press, the approved call runs, no draft was shown
  for the command, and the next model call holds nothing of `/probe`

### Requirement: A failure of a command is told and ends nothing
When `Run` of a command fails while the core runs, the runner SHALL log `command failed`, note `fault.noted` (`the
command /<name>`, without `Words`), reply `/<name> failed: <error>`, and finish the turn. No command error ends the
runner or reception. A failed command reply while the core runs SHALL be logged and noted as `fault.noted` (`the reply
of the command /<name> to your owner`). Both `fault.noted` events SHALL wake the model in a failure turn.

#### Scenario: Pipeline: A command that fails is told, and the next one runs
- **GIVEN** the agent running with the command `probe`, whose `Run` returns the error `E` once
- **WHEN** the channel hands over the owner's `/probe` with the identifier `7`, then `/probe` again
- **THEN** both are handed over with nil, the channel is sent `/probe failed: E` and then the reply of the second
  call, the journal holds `fault.noted` with action `the command /probe` and `error` `E`, the log holds one
  `command failed` with `example:7` and `probe`, and the model is called with `[failed: the command /probe: "E"]`

#### Scenario: Pipeline: A failing secret command never exposes its secret to the model
- **GIVEN** the agent running with a `Keeper` command `key` whose `Run` returns an error
- **WHEN** the owner sends `/key srv SECRET`
- **THEN** no event in the journal and no call of the engine holds `SECRET`

#### Scenario: Pipeline: A command that returns a cancelled context of its own leaves the core running
- **GIVEN** the agent running with the command `probe`, whose `Run` returns an error that is `context.Canceled`
  while the core's context lives
- **WHEN** the channel hands over the owner's `/probe`, then the owner's `hello`
- **THEN** `Run` of the agent has not returned, the channel is sent `/probe failed: context canceled`, and `hello`
  is answered

#### Scenario: Pipeline: A reply the channel does not take ends the command
- **GIVEN** the agent running with the recording command `probe`, on a channel whose next send fails
- **WHEN** the channel hands over the owner's `/probe`, then the owner's `hello`
- **THEN** the channel was asked to send the reply of `probe` once, the journal holds `fault.noted` with action
  `the reply of the command /probe to your owner` and `answer.withheld`, and `hello` is answered with the failure in
  its context

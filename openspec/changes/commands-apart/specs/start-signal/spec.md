## ADDED Requirements

### Requirement: A command runs apart from the reception

The application SHALL take a command of the core, and a press on a choice of one, from a channel without running it:
the handing over SHALL return once the call is in the line of the commands, and the command SHALL run in the
commands' part of the application. A message of the owner and a press on an approval card handed over while a
command runs SHALL be appended to the journal at once.

#### Scenario: A message sent while a command runs is answered
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect` with the address of a server that answers nothing, and at once `hello`
- **THEN** the owner receives the answer to `hello` before the reply to `/connect`

#### Scenario: Pipeline: A message handed over while a command runs is in the journal before the command ends
- **GIVEN** the agent running with the command `probe`, which waits until the test lets it return
- **WHEN** the channel hands over the owner's `/probe`, then the owner's `hello`, then the owner's press on an
  approval card
- **THEN** each handing over returns nil while `probe` waits, and the journal holds the `input.received` of `hello`
  and of the press before `probe` returns

### Requirement: Commands answer in the order they were sent

The commands' part SHALL run one command at a time, in the order the calls were handed over, a press on a choice
among them, and SHALL begin a call only after the one before it returned. The commands run beside the turns: a
command SHALL NOT wait for a turn, nor a turn for a command.

#### Scenario: Pipeline: The second command begins after the first returned
- **GIVEN** the agent running with the command `probe`, whose first call waits until the test lets it return
- **WHEN** the channel hands over the owner's `/probe one`, then a press on the choice `probe:two`
- **THEN** `probe` is not called with `two` while the first call waits, and the channel is sent the reply of the
  first call and then the reply of the second

#### Scenario: Pipeline: A command is answered while a turn runs
- **GIVEN** the agent running a turn whose engine waits
- **WHEN** the channel hands over the owner's `/probe`
- **THEN** the channel is sent the reply of `probe` while the engine waits

### Requirement: The words of a command are kept nowhere

The words of a call SHALL be held in the memory of the core alone, from the handing over until the command
returned. The core SHALL append them to no event of the journal, write them to no table and put them into no line
of the log, whether the command kept its call or not.

#### Scenario: A key given by a command is in no event
- **GIVEN** the production installation with a connector that waits for a key
- **WHEN** the owner sends `/key <name> <key>`
- **THEN** the owner is answered that the server is connected, and no row of the table `events` holds the key

#### Scenario: Pipeline: The words of a kept call are in no event and no line of the log
- **GIVEN** the agent running with a command that keeps its call and replies
- **WHEN** the channel hands over the owner's command with the word `s3cret`
- **THEN** the journal holds a `command.kept` and a `command.ended`, and neither an event of the journal nor a line
  of the log holds `s3cret`

### Requirement: A failure of a command is told and ends nothing

When `Run` of a command returns an error, the commands' part SHALL log the error `command failed` with
`request_id`, the call's identifier, `command` and `error`, SHALL reply `/<name> failed: <the error's text>` to the
address of the call, and SHALL run the next call. An error of a command, whatever it is, `context.Canceled`
included, SHALL end neither the reception nor `Run`, and leaves the message handed over.

#### Scenario: Pipeline: A command that fails is told, and the next one runs
- **GIVEN** the agent running with the command `probe`, whose `Run` returns the error `E` once
- **WHEN** the channel hands over the owner's `/probe` with the identifier `7`, then `/probe` again
- **THEN** both are handed over with nil, the channel is sent `/probe failed: E` and then the reply of the second
  call, and the log holds one `command failed` with the request `example:7` and the command `probe`

#### Scenario: Pipeline: A command that returns a cancelled context of its own leaves the core taking messages
- **GIVEN** the agent running with the command `probe`, whose `Run` returns an error that is `context.Canceled`
  while the core's context lives
- **WHEN** the channel hands over the owner's `/probe`, then the owner's `hello`, then `/probe` again
- **THEN** `Run` of the agent has not returned, the journal holds the `input.received` of `hello`, and `probe` was
  called twice

#### Scenario: Pipeline: A command that fails leaves its message handed over
- **GIVEN** an agent given a command `engine` whose `Run` returns the error `E`
- **WHEN** the channel hands over the owner's `/engine` with the identifier `7`
- **THEN** handing it over returns nil, the channel is sent `/engine failed: E`, and the journal holds nothing

### Requirement: The core's stop ends a running command

A command SHALL run in the context of the core's run. When that context ends, the command that runs SHALL have its
context ended, the calls still in the line SHALL NOT be run and SHALL each be logged with the warning
`command not run`, `request_id` and `command`, and `Run` of the agent SHALL return nil.

#### Scenario: Pipeline: A stop ends the running command and names the waiting one
- **GIVEN** the agent running with the command `probe`, which waits for the end of its context and returns its
  error
- **WHEN** the channel hands over the owner's `/probe` with the identifier `7`, then with the identifier `8`, and
  the context of the run ends
- **THEN** `Run` returns nil, `probe` was called once, and the log holds `command failed` for `example:7` and
  `command not run` for `example:8`

### Requirement: A call a command keeps stays in the journal until its command returned

`Call.Keep` SHALL append `command.kept` to the journal, with the call's identifier, its channel, its address and
its command's name, and nothing else. When `Run` of a kept call returned, with or without an error, the commands'
part SHALL append `command.ended` with the identifier. In a context that has ended the journal appends nothing, so
a call the core's stop cut short keeps no end. A journal that refuses the end SHALL end `Run` with its error.

#### Scenario: Pipeline: A kept call that ended is not run again
- **GIVEN** a journal in memory, and an agent on it whose command `probe` keeps its call and replies
- **WHEN** the channel hands over the owner's `/probe`, the agent is stopped, and a second agent starts and runs
  on the same journal
- **THEN** the journal holds one `command.kept` and one `command.ended`, and the second agent calls no command

### Requirement: A kept call without an end is answered by the core that starts next

A core that starts SHALL put every kept call that has no end into the line before it receives, in the order of
the journal, and SHALL run it with its identifier, no words, and its reply to its address, then append its end. A
kept call whose command or channel the core does not have SHALL stop the start with an error that names it.

#### Scenario: Pipeline: A kept call the core's stop cut short is run without its words by the next core
- **GIVEN** a journal in memory, and an agent on it whose command `probe` keeps its call and waits for the end of
  its context
- **WHEN** the channel hands over the owner's `/probe one` with the identifier `7`, the context of the run ends,
  and a second agent starts and runs on the same journal with a recording command `probe`
- **THEN** the second `probe` is called once, with the identifier `example:7` and no words, its reply is sent to
  the address of the first message, and the journal then holds one `command.kept` and one `command.ended` of
  `example:7`

#### Scenario: Pipeline: A kept call of a command the core does not have stops the start
- **GIVEN** a journal that holds a `command.kept` of the command `gone` without a `command.ended`
- **WHEN** an agent without the command `gone` starts
- **THEN** the start returns an error that names `gone`

## MODIFIED Requirements

### Requirement: The values of a command's call
The port SHALL declare three values and no other: `Call`, its `ID`, its `Words`, its `Reply` and its `Keep`;
`Reply`, a `Text`, its `Choices` and a `Plain` line; and `Choice`, an argument and a label. `ID` is
`<channel>:<message id>`; `Words` are the words after the command, of a press its argument alone, of a kept call
run again none; `Keep` keeps the call past the end of the core and returns the journal's error.

#### Scenario: Pipeline: The words after a command reach it
- **GIVEN** an agent given the recording command `engine`
- **WHEN** the channel hands over the owner's `/engine claude`, then a press on the choice `engine:native`
- **THEN** the command is called with the words `claude`, then with the one word `native`

## REMOVED Requirements

### Requirement: The port command.Command

**Reason**: It made an error of `Run` the failure of the handing over, so that the platform delivered the message
again: the work of a command was the reception's, and its error ended the reception. A command now runs apart from
the reception, and its error is told to the owner and logged.
**Migration**: `A failure of a command is told and ends nothing`; the port is stated by
`The port command.Command answers through a reply that cannot fail` of `engine-command` and by
`The values of a command's call`.

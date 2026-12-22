## MODIFIED Requirements

### Requirement: A command stands in the journal's order and the reception returns

For a command of the core, and for a press on a choice of one, the reception SHALL append one `input.received` of
the kind `command` to the journal, with the command's name and the words of the call, and return: it SHALL run
nothing, and SHALL keep no word of the call in the memory of the core. A message of the owner and a press on an
approval card handed over while a command runs SHALL be appended to the journal at once. An origin the journal
holds SHALL be a repeat: nothing is appended and the command is not run again.

#### Scenario: A message sent while a command runs is taken at once
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect` with the address of a server that answers nothing, and at once `hello`
- **THEN** the owner receives the reply to `/connect` and then the answer to `hello`, and in the table `events`
  the `input.received` of `hello` was created before the `turn.finished` of the command

#### Scenario: Pipeline: A message handed over while a command runs is in the journal before the command ends
- **GIVEN** the agent running with the command `probe`, which waits until the test lets it return
- **WHEN** the channel hands over the owner's `/probe`, then the owner's `hello`, then the owner's press on an
  approval card
- **THEN** each handing over returns nil while `probe` waits, and the journal holds the `input.received` of `hello`
  and of the press, and no `turn.finished` of the command, before `probe` returns

#### Scenario: Pipeline: A command handed over twice runs once
- **GIVEN** the agent running with the recording command `probe`
- **WHEN** the channel hands over the owner's `/probe` with the identifier `7` twice
- **THEN** both are handed over with nil, `probe` was called once, and the journal holds one `input.received`
  with the origin `example:7`

### Requirement: Commands and turns run in the order they were sent

A command SHALL be a turn of the journal: the runner SHALL run it when its turn is the first open turn, one at a
time, in place of the model call of a turn, and SHALL end it with the events of a turn: `turn.started` before the
command is called, `turn.finished` when it returned, and `answer.withheld`. A command sent during a turn SHALL run
after that turn's answer; a message sent while a command runs SHALL be answered after the command. The application
SHALL start no goroutine for a command and SHALL append no event of a type of its own for one.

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

### Requirement: A command is no input of the model

The turn of a command SHALL close no approval, start no draft, call no engine and add nothing to the context of
the model. An approval pending when a command comes SHALL stay pending, and its press SHALL be taken as before.

#### Scenario: Pipeline: A command leaves a pending approval pending
- **GIVEN** the agent running with the recording command `probe`, and a turn that requested an approval whose card
  is shown
- **WHEN** the channel hands over the owner's `/probe`, then the owner's press that approves the card
- **THEN** the journal holds no `approval.decided` before the press, the approved call runs, no draft was shown
  for the command, and the next model call holds nothing of `/probe`

### Requirement: A failure of a command is told and ends nothing

When `Run` of a command returns an error, the runner SHALL log the error `command failed` with `request_id`, the
call's origin, `command` and `error`, SHALL reply `/<name> failed: <the error's text>` to the address of the call,
SHALL end the turn of the command as it ends one that returned without an error, and SHALL go on. An error of a
command, whatever it is, `context.Canceled` included, SHALL be the error of neither the runner nor the reception,
and SHALL NOT be the failure of a turn the model is told of. A reply the channel did not take SHALL be logged and
not sent again.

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
context ended, no `turn.finished` SHALL be appended for it, nothing SHALL be appended for a command behind it, and
`Run` of the agent SHALL return nil.

#### Scenario: Pipeline: A stop ends the running command and leaves it without an end
- **GIVEN** the agent running with the command `probe`, which waits for the end of its context and returns its
  error
- **WHEN** the channel hands over the owner's `/probe` twice, with the identifiers `7` and `8`, and the context of
  the run ends
- **THEN** `Run` returns nil, `probe` was called once, and the journal holds of the two commands two
  `input.received`, one `turn.started` and no `turn.finished`

### Requirement: What start-signal stores
The capability SHALL store the field `command` in the `data` of an `input.received`: a command's name without the
slash, absent for none. Of an input of the kind `message` it is the command the message begins with; the mark
`[command /<name>]` SHALL NOT be stored. Of an input of the kind `command` it is the command of the core, and the
field `words` holds the words of the call as the journal keeps them. No secret is kept.

#### Scenario: Pipeline: The mark is written from the stored name after a restart
- **GIVEN** a journal with an `input.received` whose message text is `/help` and whose `command` is `help`
- **WHEN** the agent starts and runs its turn
- **THEN** the message of that input in the model call is `[command /help]`, a line break and `/help`, and the
  stored message is still `/help`

### Requirement: start-signal is built of these packages
The capability SHALL be built of `internal/command`, the port of the core's own commands; `internal/agent`, whose
`intake.go` puts a command's name into the input, of a command of the core with its words, whose `command.go` runs
the command of a turn, and whose `context.go` writes the mark; `internal/command/enginecommand`, the command
`/engine`; `internal/command/commandtest`, a recording command for tests; and the channel adapter, which names the
command.

#### Scenario: Pipeline: A command the core does not own enters the journal
- **GIVEN** an agent given the one command `engine`
- **WHEN** the channel hands over the owner's `/help` with the command `help`
- **THEN** the command `engine` is not run, and the journal holds an `input.received` of the kind `message` whose
  `command` is `help`

## ADDED Requirements

### Requirement: The journal keeps the words of a command and never its secret

The words of a call SHALL be kept in the `input.received` of the command and nowhere else. A command that offers
`command.Keeper` SHALL be given the words of its call by the reception before the journal is given anything: it
keeps the secret among them and returns the words the journal keeps. An error of `Keep` SHALL fail the handing
over: nothing is appended and the message is not confirmed. The core SHALL put no word of a command into a line of
the log.

#### Scenario: A key given by a command is in no event
- **GIVEN** the production installation with a connector that waits for a key
- **WHEN** the owner sends `/key <name> <key>`
- **THEN** the owner is answered that the server is connected, no row of the table `events` holds the key, and the
  `input.received` of the command holds the server's name

#### Scenario: Pipeline: The journal is given the words a keeper returned
- **GIVEN** the agent running with a command `probe` that offers `command.Keeper`, whose `Keep` returns the first
  word alone, and records what it is called with
- **WHEN** the channel hands over the owner's `/probe name s3cret`
- **THEN** `Keep` was called once with `name` and `s3cret`, `Run` was called with the one word `name`, and neither
  an event of the journal nor a line of the log holds `s3cret`

#### Scenario: Pipeline: A keeper that fails leaves nothing in the journal
- **GIVEN** the agent running with a command `probe` whose `Keep` returns the error `E`
- **WHEN** the channel hands over the owner's `/probe name s3cret`
- **THEN** handing it over fails with `E`, `Run` is not called, and the journal holds no input of the command

#### Scenario: Pipeline: The words of a command are in no line of the log
- **GIVEN** the agent running with the recording command `probe`
- **WHEN** the channel hands over the owner's `/probe w0rd`
- **THEN** `probe` is called with the word `w0rd`, and no line of the log holds `w0rd`

### Requirement: A command the core's end cut short is run again

A core that starts SHALL run every command whose turn the journal holds open, in the journal's order, with the
words the journal keeps. A command whose turn was started by a core that ended SHALL be called with `Call.Again`
true, and any other with it false. A turn of a command that is not among the commands of the core SHALL be the
runner's error, which names the turn and the command.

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
- **THEN** the second `probe` is called twice, with `one` and `Again` true, then with `two` and `Again` false, its
  two replies are sent, and a third agent on the same journal calls no command and sends nothing

#### Scenario: Pipeline: A cut command the core no longer has stops the runner
- **GIVEN** a journal that holds an `input.received` of the kind `command` of the command `gone` with the origin
  `example:7` and nothing after it
- **WHEN** an agent without the command `gone` starts and runs on it
- **THEN** `Run` returns an error that names `example:7` and `gone`, and nothing is sent

## REMOVED Requirements

### Requirement: The words of a command are kept nowhere

**Reason**: It kept every word of every command out of the journal because one word of one command is a secret, so
the words lived in the memory of the core, which a restart loses.
**Migration**: `The journal keeps the words of a command and never its secret`.

### Requirement: A command the core's end cut short is told and not run

**Reason**: It followed from words kept in memory alone. The journal now keeps the words, and the core that starts
runs the command.
**Migration**: `A command the core's end cut short is run again`.

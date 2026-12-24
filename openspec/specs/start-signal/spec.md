# start-signal Specification

## Purpose

A messenger's client sends its own signals to Duq as commands. Every command of the owner, a bare `/start` included,
reaches the model marked as a command, and the model chooses whether to answer it.

## Requirements

### Requirement: Pairing by the start link is unchanged
During the pairing, a private message `/start <code>` SHALL still make its sender the owner, as `owner-identity`
states.

#### Scenario: The owner is still paired by the start link
- **GIVEN** an installation waiting for the owner in Telegram
- **WHEN** the owner opens the pairing link and presses Start
- **THEN** the installer prints the owner, and Duq greets the owner in Telegram

### Requirement: Every command of the owner reaches the model marked as a command
A message of the owner with a `bot_command` entity at offset 0 inside its text SHALL reach the model with `command`
(without `/` or `@<bot username>`). If that entity lies outside the text, the adapter SHALL log
`telegram entity outside its text` with `chat` and `message`, and hand the message over as plain text without a
command. The core SHALL answer only `engine`, `connect`, `connectors`, `key` by itself.

#### Scenario: A bare start of the owner reaches the model
- **GIVEN** a running core
- **WHEN** the owner presses Start in the bot's chat, or sends `/start`
- **THEN** the journal holds an `input.received` whose message text is `/start` and whose `command` is `start`,
  followed by the `turn.started` and the `model.replied` of its turn
- **AND** the owner receives the model's answer, or nothing when the model answers `NO_REPLY`

#### Scenario: A start with the bot's username carries the bare name
- **WHEN** the owner sends `/start@<bot username>`
- **THEN** the journal holds an `input.received` whose `command` is `start`

#### Scenario: A command with text carries its name and keeps the text
- **WHEN** the owner sends `/start hello`
- **THEN** the journal holds an `input.received` whose message text is `/start hello` and whose `command` is `start`

#### Scenario: A slash without the platform's mark is no command
- **WHEN** the owner sends a text that begins with `/` and Telegram marks no `bot_command` at offset 0
- **THEN** the journal's `input.received` has no `command`, and the model sees the text as written

#### Scenario: Pipeline: An entity outside the text is handed over as plain text and reception continues
- **GIVEN** a Telegram channel
- **WHEN** `Receive` takes a private message `/a` with a `bot_command` entity at offset 0 of length `9`, `0`, or `-1`,
  followed by another private message `hello`
- **THEN** `/a` is handed to `accept` with its text and no command, `telegram entity outside its text` is logged with
  `chat` and `message`, and `hello` is taken in the next update

#### Scenario: Pipeline: An error of accept stops Receive without confirming the update
- **GIVEN** a Telegram channel whose `accept` returns an error
- **WHEN** `Receive` takes a private message
- **THEN** `Receive` returns that error and does not advance the offset past the update

### Requirement: The model sees the command's mark
The model SHALL see the message of a `kindMessage` input preceded by its channel source line (`[channel: <channel>, modality: text]`) and, when `command` is non-empty, `[command /<name>]` before the message text.

#### Scenario: The model sees the mark
- **WHEN** the core makes the model call of the turn of the owner's `/help` on `telegram`
- **THEN** the message of that input in the call is `[channel: telegram, modality: text]\n[command /help]\n/help`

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

### Requirement: The package internal/command imports the standard library only
`internal/command` SHALL hold the interface `Command`, the values `Call`, `Reply` and `Choice`, and no logic. It
SHALL import the standard library only. `internal/command/enginecommand` SHALL import the standard library and
`internal/command`, and only `cmd/duq` SHALL import it. `internal/command/commandtest` SHALL import the same two
and SHALL be imported by test files only.

#### Scenario: Pipeline: The import rules of the commands hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a file of `internal/command` that imports a package of this module, or a non-test file
  that imports `internal/command/commandtest`, fails it

### Requirement: The values of a command's call
The port SHALL declare three values and no other: `Call`, its `ID`, its `Words` and its `Reply`; `Reply`, a `Text`,
its `Choices` and a `Plain` line; and `Choice`, an argument and a label. `ID` is `<channel>:<message id>`; `Words` are the words after the command, of a press its argument alone; `Plain` is
a line added after `Text` in a channel without choices.

#### Scenario: Pipeline: The words after a command reach it
- **GIVEN** an agent given the recording command `engine`
- **WHEN** the channel hands over the owner's `/engine claude`, then a press on the choice `engine:native`
- **THEN** the command is called with the words `claude`, then with the one word `native`

### Requirement: The application runs a command past the journal
`intake.go` SHALL decide once whether the sender is the owner, and SHALL give a command the words the channel cut
after its name, `channel.Inbound.Words`; it SHALL parse no text. `command.go` SHALL send a reply as buttons whose
identifiers are `<command>:<argument>` in a channel with `channel.Choices`, else as `Text`, a line break and
`Plain`, and SHALL be the one place that builds and reads that identifier.

#### Scenario: Pipeline: A reply with choices is plain text in a channel without buttons
- **GIVEN** an agent whose channel does not implement `channel.Choices`, given a command that replies the text `A`
  with one choice and the plain line `B`
- **WHEN** the owner calls the command
- **THEN** the channel is sent `A`, a line break and `B`

### Requirement: The engine command is built by one constructor
`enginecommand.New`, given the current engine, the names of the engines and the function of the switch, SHALL
return the command `engine`, a `*Command` that implements `command.Command`; it keeps a copy of the names. It
reaches the node only through the function of the switch, which `cmd/duq` gives it, and imports no port but
`internal/command`.

#### Scenario: Pipeline: The engine command does not see a later change of the names it was given
- **GIVEN** a command built with the names `claude` and `native`, the first current
- **WHEN** the caller's slice is changed to hold `other` and the command is called without words
- **THEN** its reply offers the one choice `native`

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

### Requirement: start-signal reads no variable and uses no library
The capability SHALL read no variable and use no library: the name of a command comes from the platform's own mark
through the channel adapter, and the commands of the core are the values `cmd/duq` gives as `Parts.Commands`.
Nothing of it is written by hand in place of a library.

#### Scenario: A command is marked on an installation without a variable of it
- **GIVEN** the production installation, whose `.env` holds no variable that names a command
- **WHEN** the owner sends `/start`
- **THEN** the journal holds an `input.received` whose `command` is `start`

### Requirement: A stranger's start command is answered as any text of a stranger
The owner check SHALL come before the command: anybody but the owner who sends `/start` SHALL receive
`This is a private assistant. It does not talk to strangers.`, and nothing of the message SHALL be kept, as for any
other text of a stranger.

#### Scenario: Pipeline: A stranger's start gets the stranger's reply
- **GIVEN** a core whose owner is known in the channel in memory `example` as `4242`
- **WHEN** the channel hands over the command `/start` of the sender `41`
- **THEN** the channel is sent `This is a private assistant. It does not talk to strangers.` to `41` and nothing else,
  and the journal holds no new event

### Requirement: A command stands in the journal's order and the reception returns
For a command of the core, and for a press on a choice of one, the reception SHALL append one `input.received` of the
kind `command`, with the command's name and the words of the call, and return: it SHALL run nothing and keep no word
of the call in memory. A message of the owner and a press on an approval card handed over while a command runs SHALL
be appended to the journal at once. An origin the journal holds SHALL be a repeat: nothing is appended and the command
is not run again.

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

## ADDED Requirements

### Requirement: start-signal is built of these packages
The capability SHALL be built of `internal/command`, the port of the core's own commands; `internal/agent`, whose
`intake.go` puts a command's name into the input and whose `command.go` runs the core's commands past the journal,
and whose `context.go` writes the mark; `internal/command/enginecommand`, the command `/engine`;
`internal/command/commandtest`, a recording command for tests; and the channel adapter, which names the command.

#### Scenario: Pipeline: A command the core does not own enters the journal
- **GIVEN** an agent given the one command `engine`
- **WHEN** the channel hands over the owner's `/help` with the command `help`
- **THEN** the command `engine` is not run, and the journal holds an `input.received` whose `command` is `help`

### Requirement: The package internal/command imports the standard library only
`internal/command` SHALL hold the interface `Command`, the values `Call`, `Reply` and `Choice`, and no logic. It
SHALL import the standard library only. `internal/command/enginecommand` SHALL import the standard library and
`internal/command`, and only `cmd/duq` SHALL import it. `internal/command/commandtest` SHALL import the same two
and SHALL be imported by test files only.

#### Scenario: Pipeline: The import rules of the commands hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a file of `internal/command` that imports a package of this module, or a non-test file
  that imports `internal/command/commandtest`, fails it

### Requirement: The port command.Command
A command of the core SHALL be a value of `command.Command`: `Name`, the name the owner calls it by, without the
slash; and `Run`, which answers one call through the call's `Reply`.
The port names no error: an error of `Run` fails the handing over of the message, so that the platform delivers it
again; an error for the owner is a reply.

#### Scenario: Pipeline: A command that fails leaves its message unconfirmed
- **GIVEN** an agent given a command `engine` whose `Run` returns the error `E`
- **WHEN** the channel hands over the owner's `/engine` with the identifier `7`
- **THEN** handing it over fails with `message telegram:7: /engine: E`, and the journal holds nothing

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
The capability SHALL store the field `command` in the `data` of an `input.received` of the kind `message`, a row of
the table `events` that `telegram-text-turn` states: the command's name without the slash, absent for none. The mark
`[command /<name>]` SHALL NOT be stored: it is written when the context is assembled. A command of the core stores
nothing. No secret is kept.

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

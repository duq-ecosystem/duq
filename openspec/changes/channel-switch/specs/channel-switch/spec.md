## ADDED Requirements

### Requirement: The core runs every added channel

A registered channel SHALL be added when the store of secrets keeps its credential under `channel/<name>` and the
owner has an account in it. The core SHALL build every added channel through its adapter, have its platform accept
its credential, and run all of them. The default channel SHALL be one of them, built and refused as before this
change.

#### Scenario: The owner talks to Duq as before
- **GIVEN** the production installation, where `telegram` alone is added
- **WHEN** the owner sends `hello`, and then asks for a tool with consequences and approves its card
- **THEN** each is answered in the same chat, and the tool runs once

#### Scenario: Pipeline: The core is given every added channel
- **GIVEN** the core's function with three channel adapters given by the test, `one`, `two` and `three`, the
  default channel `one`, the credentials of `one` and `two` kept, and an owner with accounts in `one`, `two` and
  `three`
- **WHEN** the core starts
- **THEN** it receives from `one` and `two`, and `three` was not built

#### Scenario: Pipeline: A channel without an account of the owner is not run
- **GIVEN** the same adapters, the credentials of `one` and `two` kept, and an owner with an account in `one` alone
- **WHEN** the core starts
- **THEN** it receives from `one` alone

### Requirement: An added channel that does not start stops the core

An added channel that cannot be built, or whose credential its platform refuses, SHALL stop the core with an error
that names the channel, as the default channel does. The core SHALL NOT run without a channel that is added.

#### Scenario: Pipeline: An added channel its platform refuses stops the core
- **GIVEN** the added channels `one` and `two`, where the check of `two` fails with `boom`
- **WHEN** the core starts
- **THEN** it exits with 1 and one line that holds `boom`, and receives from no channel

### Requirement: Every channel goes the one path

A message of the owner in any channel the core runs SHALL pass the one intake into the one journal, in the order
the messages arrived, and SHALL be answered by one turn in the channel and at the address it came from. The
application SHALL hold no queue, journal or runner per channel.

#### Scenario: Pipeline: Two channels are one queue
- **GIVEN** the agent with the channels in memory `one` and `two`, the default channel `one`, and an owner with an
  account in each
- **WHEN** the owner sends `first` in `two`, and then `second` in `one`
- **THEN** the journal holds the `input.received` of `first` before that of `second`, each with the name of its
  channel
- **AND** the answer to `first` is sent in `two` and the answer to `second` in `one`, each once, in that order

### Requirement: Approvals and the greeting are the default channel's

The core SHALL show the card of an approval, greet the owner on a version and tell a notice in the default channel,
at the address of the owner's account in it, whatever channel the turn came from. It SHALL close a card through the
channel its `approval.requested` names, so a card shown before a switch of the default channel loses its buttons
where it was shown.

#### Scenario: Pipeline: A turn of another channel shows its card in the default channel
- **GIVEN** the agent with the channels in memory `one` and `two`, the default channel `one`
- **WHEN** the owner asks in `two` for a tool with consequences
- **THEN** the card is sent in `one`, at the address of the owner's account in `one`, and the answer in `two`

#### Scenario: Pipeline: A card is closed in the channel it was shown in
- **GIVEN** a journal with an approval shown in `one` and not decided, and an agent started on it with the channels
  `one` and `two` and the default channel `two`
- **WHEN** the owner presses `Approve` on the card in `one`
- **THEN** the buttons are removed in `one`, at the card's address, and `two` is asked nothing of the card

### Requirement: The channel command shows the default channel

To `/channel` of the owner without a name the core SHALL answer by itself, in the channel the command came from,
with `Default channel: <name>` and one choice per other channel it runs that shows approvals, in the order of their
names. In a channel without choices it SHALL add the line `Switch: /channel <name>, …` of those channels. With no
such channel the answer SHALL be the text alone.

#### Scenario: The channel command shows the one channel
- **GIVEN** the production installation, where `telegram` alone is added
- **WHEN** the owner sends `/channel` in Telegram
- **THEN** the owner receives `Default channel: telegram`, with no button

#### Scenario: Pipeline: The channel command shows a choice for every other channel
- **GIVEN** the channel command of a core whose default channel is `two`, with the other channels `one` and `three`
- **WHEN** the command runs without a word
- **THEN** the one reply is `Default channel: two` with the choices `one` and `three` and the plain line
  `Switch: /channel one, /channel three`

#### Scenario: Pipeline: The channel command of one channel has no choice and no line
- **GIVEN** the channel command of a core whose default channel is `one`, with no other channel
- **WHEN** the command runs without a word
- **THEN** the one reply is `Default channel: one`, with no choice and an empty plain line

#### Scenario: Pipeline: A running channel without approvals is not offered
- **GIVEN** the core's function with the added channels `one`, which shows approvals, and `two`, which does not,
  and the default channel `one`
- **WHEN** the owner sends `/channel` in `one`
- **THEN** the owner is sent `Default channel: one` and nothing else

### Requirement: A switch of the default channel is asked of the node

On a press of the owner on a channel's button, or on `/channel <name>` of the default channel or of a channel the
command offers, the core SHALL send `Switching the default channel to <name>.` and ask the node named by
`DUQ_NODE_NAME` to switch. When the node switched and the core still runs with that default channel, the core SHALL
answer as to `/channel` without a name. When the core's context ended meanwhile, the command SHALL send nothing
more and return nil.

#### Scenario: The running default channel is asked of the node
- **GIVEN** the production installation, where `telegram` alone is added
- **WHEN** the owner sends `/channel telegram`, and then `hello`
- **THEN** the owner receives `Switching the default channel to telegram.`, then `Default channel: telegram`, and
  then an answer to `hello`
- **AND** `.env` on the server names `telegram`, and the journal of the unit of the node holds a JSON line with
  `msg` equal to `channel switched` and `channel` equal to `telegram`

#### Scenario: Pipeline: A name asks the node with the identifier of the call
- **GIVEN** the channel command of a core whose default channel is `one`, with the other channel `two`, whose
  switch records what it is asked and returns only when its context ends
- **WHEN** the command runs with the word `two` as the call `example:7`, and the context ends
- **THEN** the switch was asked once, for `two` with the identifier `example:7`
- **AND** the one reply is `Switching the default channel to two.`, and `Run` returns nil

#### Scenario: Pipeline: The running default channel is asked of the node and answered with the menu
- **GIVEN** the channel command of a core whose default channel is `one`, with the other channel `two`, whose
  switch succeeds
- **WHEN** the command runs with the word `one`
- **THEN** the switch was asked for `one`, and the replies are `Switching the default channel to one.` and then
  `Default channel: one` with the choice `two`

### Requirement: A name Duq cannot switch to is refused before the node

For a name that is neither the default channel nor a channel the command offers, the core SHALL send
`Default channel not switched: <name> is not a channel Duq runs with approvals.`, SHALL NOT ask the node, and SHALL
keep running with its default channel.

#### Scenario: A channel Duq does not run is refused in the chat
- **GIVEN** the production installation, where `telegram` alone is added
- **WHEN** the owner sends `/channel signal`, and then `hello`
- **THEN** the owner receives `Default channel not switched: signal is not a channel Duq runs with approvals.` and
  then an answer to `hello`
- **AND** the journal of the unit of the node holds no line `channel switch request` of that message

#### Scenario: Pipeline: A name the command does not offer is refused before the node
- **GIVEN** the channel command of a core whose default channel is `one`, with the other channel `two`, whose
  switch records what it is asked
- **WHEN** the command runs with the word `three`
- **THEN** the one reply is `Default channel not switched: three is not a channel Duq runs with approvals.`, and
  the switch was not asked

### Requirement: A switch of the default channel that fails is told with its cause

When the node answers with an error or is not connected, the core SHALL send
`Default channel not switched: <the error's text>`. When the node answers that it switched and the core still runs
with another default channel, the core SHALL send `Default channel not switched: the stack was not started again.`
In both cases the core SHALL keep running with its default channel.

#### Scenario: Pipeline: The node's error of a channel switch is told
- **GIVEN** the channel command of a core whose default channel is `one`, with the other channel `two`, whose
  switch fails with `boom`
- **WHEN** the command runs with the word `two`
- **THEN** it replies `Switching the default channel to two.` and then `Default channel not switched: boom`, and
  `Run` returns nil

#### Scenario: Pipeline: A channel switch that did not restart the core is told
- **GIVEN** the channel command of a core whose default channel is `one`, with the other channel `two`, whose
  switch succeeds
- **WHEN** the command runs with the word `two`
- **THEN** the last reply is `Default channel not switched: the stack was not started again.`

### Requirement: A channel switch the core's end cut short is answered by the core that starts

The channel command SHALL offer `command.Resumer`: `Resume` SHALL answer as `/channel` without a name is answered
and SHALL NOT ask the node. The core that starts after a switch runs the channel the call came from, which stays
added, so it SHALL answer the call of the switch in that channel and at its address, with the default channel it
was started with.

#### Scenario: Pipeline: The channel command resumes with the default channel and the choices
- **GIVEN** the channel command of a core whose default channel is `two`, with the other channel `one`, whose
  switch records what it is asked
- **WHEN** `Resume` is called with a call without words
- **THEN** the reply is `Default channel: two` with the choice `one`, and the switch is not asked

#### Scenario: Pipeline: A command cut short is resumed in the channel it was called from
- **GIVEN** a journal with the `command.received` of a command called in `one` and no `command.ended`, and an
  agent started on it with the channels in memory `one` and `two`, the default channel `two`, and that command,
  which resumes
- **WHEN** the agent runs
- **THEN** the reply of `Resume` is sent in `one`, at the address of the call, once, `two` is sent nothing, and the
  journal gains the `command.ended` of the call

### Requirement: The channel command is the owner's and leaves no input

The core SHALL append no `input.received` of `/channel` or of a press on its choice, and the model SHALL NOT see
them. Of each the journal holds `command.received` and `command.ended` alone, which hold no word of it. A stranger's
`/channel` SHALL get the stranger's reply, and a stranger's press on a choice SHALL be ignored.

#### Scenario: Pipeline: The channel command leaves the journal as it was
- **GIVEN** the core's function with the channel in memory `one`, added and the default one
- **WHEN** the owner sends `/channel`, then `/channel three`, and a stranger sends `/channel one` and presses the
  choice `channel:one`
- **THEN** the journal holds no `input.received` of them and no event that holds `three`, the stranger is sent the
  stranger's reply once, and the switch was not asked

### Requirement: One command switches the default channel

`duq switch-channel <channel>`, run from the install directory, SHALL write the channel into `.env` as
`DUQ_DEFAULT_CHANNEL`, keep every other value, start the stack and print `Default channel: <name>` last, once the
stack has started. An `.env` that names the channel already SHALL be left as it is and the stack started. It SHALL
ask nothing and SHALL NOT touch the store of secrets, the node, `compose.yaml` or the image.

#### Scenario: Pipeline: A switch to another channel writes its one variable
- **GIVEN** an install directory whose `.env` holds the default channel `one`, and the channel adapters `one` and
  `two` given by the test
- **WHEN** the installation is switched to the channel `two`
- **THEN** `.env` holds `DUQ_DEFAULT_CHANNEL=two` and every other variable with the value it held, the stack was
  started once, and the last line printed is `Default channel: two`

#### Scenario: Pipeline: A switch to the channel of the installation starts the stack alone
- **GIVEN** an install directory whose `.env` holds the default channel `one`
- **WHEN** the installation is switched to the channel `one`
- **THEN** the stack is started, and `.env` is as it was

### Requirement: A channel switch that cannot be made changes nothing

`duq switch-channel` SHALL end with a non-zero exit status and leave `.env` as it was for a name of no channel
adapter, with `no channel adapter named "<name>"`, and for an install directory without `.env`. Arguments that are
not one name SHALL end it with the status 2 and `usage: duq switch-channel <channel>`. A stack that does not start
SHALL end it after `.env` was written: run again, it starts the stack.

#### Scenario: Pipeline: An unknown channel is refused and changes nothing
- **GIVEN** an install directory whose `.env` holds the default channel `one`, and the channel adapter `one` alone
- **WHEN** the installation is switched to the channel `two`
- **THEN** it fails with `no channel adapter named "two"`, `.env` is as it was, and the stack was not started

#### Scenario: Pipeline: A channel switch whose stack did not start is not printed
- **GIVEN** an installation on the channel `one` whose stack fails to start with `boom`
- **WHEN** it is switched to the channel `two`
- **THEN** it fails with `boom`, `.env` holds `DUQ_DEFAULT_CHANNEL=two`, and `Default channel: two` is not printed

#### Scenario: Pipeline: A channel switch without its one argument prints the usage
- **WHEN** `duq switch-channel` is called through the program's function with no argument, and with two
- **THEN** each returns 2 and standard error is `duq: usage: duq switch-channel <channel>`

### Requirement: Adding a channel is one adapter

A new channel SHALL take one package under `internal/channel` that implements the port and declares its
`adapter.Adapter`, one line of `registry.Adapters`, and one strict import rule of that package in `.golangci.yaml`.
It SHALL take no change of `internal/agent`, of `internal/command`, or of `cmd/duq`: the composition root names no
channel adapter and reaches the channels through the registry alone.

#### Scenario: Pipeline: The core's composition root names no channel adapter
- **WHEN** a file of `cmd/duq` or of `internal/agent` imports a package of a channel adapter
- **THEN** the linter refuses it

#### Scenario: Pipeline: The core runs a channel it was given by the registry alone
- **GIVEN** the core's function with a registry of the test that holds the channels in memory `one` and `two`, both
  added
- **WHEN** the owner sends `hello` in `two`
- **THEN** the answer is sent in `two`, and `one` is sent nothing

### Requirement: channel-switch is built of these packages

The capability SHALL be built of `internal/command/channelcommand`, the request `SwitchChannel` of
`internal/nodes`, `duq switch-channel` of `internal/install` and the added channels of `cmd/duq`, joined in
`cmd/duq` alone. `channelcommand` SHALL import the standard library and `internal/command` only and SHALL be
imported only by `cmd/duq`; it repeats nothing of the writing of `.env` or of the start of the stack.

#### Scenario: Pipeline: The linter holds the imports of the channel command
- **WHEN** a file of `internal/command/channelcommand` imports `internal/nodes`, `internal/channel`,
  `internal/channel/registry` or a module other than this one, or a file outside `cmd/duq` imports
  `internal/command/channelcommand`
- **THEN** the linter refuses it

### Requirement: What channel-switch stores

The capability SHALL store nothing of its own: no table, row, secret or variable. The default channel SHALL be kept
in one place, `DUQ_DEFAULT_CHANNEL` of `.env`, which the installer and `duq switch-channel` write; the core holds it
as the value it was started with. Which channels are added SHALL be read at each start from the secrets
`channel/<name>` and the owner's accounts. Of a call the journal SHALL hold `command.received` and `command.ended`
alone.

#### Scenario: The default channel is kept in the configuration alone
- **GIVEN** the production installation
- **WHEN** the owner sends `/channel telegram`, and after `Default channel: telegram` the stack is restarted
- **THEN** `.env` names `telegram` once, the journal holds of the command one `command.received` and one
  `command.ended`, neither of which names `telegram` as a word of the call, and the core that starts answers
  `/channel` with `Default channel: telegram` and sends nothing by itself

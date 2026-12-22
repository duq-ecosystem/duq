## ADDED Requirements

### Requirement: A switch to another engine is asked of the node

On a press of the owner on an engine's button, or on `/engine <name>`, with a name other than the engine the core
runs on, the core SHALL send `Switching the engine to <name>.` and ask the node named by `DUQ_NODE_NAME` to switch.
For the engine it runs on, which the core knows from its own configuration, it SHALL answer as it answers `/engine`
without a name, and SHALL NOT ask the node. When the core's context ended while the node was asked, the command
SHALL send nothing more and return nil.

#### Scenario: The engine Duq runs on is answered at once
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine antigravity`, and then `hello`
- **THEN** the owner receives `Engine: antigravity` with the buttons `claude` and `native`, no
  `Switching the engine to antigravity.`, and then an answer to `hello`

#### Scenario: Pipeline: The engine the core runs on is answered without the node
- **GIVEN** the engine command of a core on `three` among `one`, `two` and `three`, whose switch fails with `boom`
- **WHEN** the command runs with the word `three`
- **THEN** the one reply is `Engine: three` with the choices `one` and `two`, and the switch was not asked

#### Scenario: Pipeline: A switch cut short by the end of the core says nothing more
- **GIVEN** the engine command of a core on `native`, whose switch returns only when its context ends
- **WHEN** the command runs with the word `claude`, and the context ends
- **THEN** the one reply is `Switching the engine to claude.`, and `Run` returns nil

### Requirement: A switch that fails is told in words of the owner

When the node answers with an error, the core SHALL send `Engine not switched: <the error's text>` and keep running
on its engine. When no node is connected it SHALL send
`Engine not switched: the program on the server that switches the engine is not connected`. When the node answers
that it switched and the core still runs, the core SHALL send
`Engine not switched: the stack was not started again.`

#### Scenario: An unknown engine is refused in the chat
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine gpt`
- **THEN** the owner receives `Switching the engine to gpt.` and then a message that begins with
  `Engine not switched:` and names `unknown engine "gpt"`
- **AND** the owner's next message is answered by `antigravity`

#### Scenario: A switch without the program that switches is refused in plain words
- **GIVEN** the production installation on `antigravity`, with `duq-node` stopped
- **WHEN** the owner sends `/engine claude`, and then `/engine antigravity`
- **THEN** the owner receives `Switching the engine to claude.`, then
  `Engine not switched: the program on the server that switches the engine is not connected`, and then
  `Engine: antigravity` with its buttons

#### Scenario: Pipeline: The node's error is told
- **GIVEN** a core on `native` whose node fails with `boom`
- **WHEN** the owner sends `/engine claude`
- **THEN** the owner is sent `Engine not switched: boom`

#### Scenario: Pipeline: A switch that did not restart the core is told
- **GIVEN** a core on `native` whose node answers that it switched
- **WHEN** the owner sends `/engine claude`
- **THEN** the owner is sent `Engine not switched: the stack was not started again.`

### Requirement: The core that starts after a switch answers its call

The call of a switch that the core's end cut short SHALL be run again by the core that starts, as every command
is. That core runs on the engine asked for, so it SHALL answer `Engine: <name>` with the choices of the other
engines, in the channel and at the address of the call, without the node and without a second
`Switching the engine to <name>.`

#### Scenario: A press switches the engine
- **GIVEN** the production installation on `antigravity`, with `claude` signed in before
- **WHEN** the owner presses `claude` under the answer to `/engine`
- **THEN** the owner receives `Switching the engine to claude.` once and then `Engine: claude` with the buttons
  `antigravity` and `native`
- **AND** `.env` on the server names `claude`, and the owner's next message is answered

#### Scenario: A name switches the engine
- **GIVEN** the production installation on `claude`
- **WHEN** the owner sends `/engine antigravity`
- **THEN** the owner receives `Switching the engine to antigravity.` once and then `Engine: antigravity` with the
  buttons `claude` and `native`

#### Scenario: A message sent during a switch is answered by the new core
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine claude` and at once `hello`
- **THEN** the owner receives `Switching the engine to claude.`, `Engine: claude` once, and then one answer to
  `hello`

### Requirement: The engine command is the owner's and the model is given nothing of it

The core SHALL append `/engine` of the owner, and the owner's press on a choice of it, to the journal as an input
of the kind `command`, and the model SHALL NOT be given anything of it. A stranger's `/engine` SHALL get the
stranger's reply; a press on a choice of anybody but the owner, and a press whose identifier does not begin with
`engine:`, SHALL be ignored and leave no event.

#### Scenario: Pipeline: The engine command leaves an input of its kind and nothing for the model
- **WHEN** the owner sends `/engine`, then `/engine native` to a core on `native`, then `hello`
- **THEN** the journal holds two `input.received` of the kind `command` and none of the kind `message` of them,
  and the model call of `hello` holds no message of them

#### Scenario: Pipeline: A stranger's engine command gets the stranger's reply
- **WHEN** a stranger sends `/engine claude`
- **THEN** the stranger is sent the stranger's reply, and the node is asked nothing

#### Scenario: Pipeline: A stranger's press and an unknown choice are ignored
- **WHEN** a stranger presses the choice `engine:claude`, and the owner presses the choice `other:1`
- **THEN** nobody is sent anything, the node is asked nothing, both are accepted, and the journal holds no event of
  them

## MODIFIED Requirements

### Requirement: What engine-command stores
The capability SHALL store, of each call, the `input.received` of the kind `command` the application appends for
every command, whose `words` hold the engine asked for, if any, with the events of its turn, and nothing else: no
table, no row of its own, no secret. The engine an installation runs on SHALL be kept in one place, `DUQ_ENGINE`
of `.env` on the server, which `duq switch` rewrites; the core SHALL hold it only as the value it was started with,
and SHALL NOT read it from the journal.

#### Scenario: The switched engine is kept in the configuration alone
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine claude`, and after `Engine: claude` the stack is restarted
- **THEN** `.env` names `claude`, the journal holds of the command one `input.received` of the kind `command`
  whose turn is closed, and the core that starts answers `/engine` with `Engine: claude` and sends nothing by
  itself

### Requirement: The port command.Command answers through a reply that cannot fail
`command.Command` SHALL offer its `Name` and `Run`, which answers one `Call`: its identifier
(`<channel>:<message id>`), its words and its `Reply`, which returns nothing. A command MAY offer
`command.Keeper`, whose `Keep` is given the words of a call before the journal and returns the words the journal
keeps. An error of `Run` SHALL be the command's failure, told to the owner; an error of `Keep` SHALL fail the
handing over. The port names no error.

#### Scenario: Pipeline: The node's error of a switch is told to the owner
- **GIVEN** the engine command of a core on `three`, whose switch fails with `boom`
- **WHEN** the command runs with the word `two`
- **THEN** it replies `Switching the engine to two.` and then `Engine not switched: boom`, and `Run` returns nil

## REMOVED Requirements

### Requirement: A switch is asked of the node

**Reason**: It asked the node for every name, the engine the core runs on included, so that `/engine <the engine
Duq runs on>` was refused when no node was connected. Which engine the core runs on, the core knows from its own
configuration.
**Migration**: `A switch to another engine is asked of the node`.

### Requirement: A switch that fails is told with its cause

**Reason**: It told a node that is not connected as `node not connected`, a word of the code and not of the owner,
and held the scenario of a failed switch to the engine the core runs on, which is no longer asked of the node; a
requirement loses a scenario only whole.
**Migration**: `A switch that fails is told in words of the owner`.

### Requirement: A switch the core's end cut short is answered by the core that starts

**Reason**: It answered by `command.Resumer`, a second way to run a command. A command the core's end cut short
is run again from the journal.
**Migration**: `The core that starts after a switch answers its call`.

### Requirement: The engine command is the owner's and leaves no input

**Reason**: A command of the core is an input of the kind `command`: it stands in the journal with its words.
**Migration**: `The engine command is the owner's and the model is given nothing of it`.

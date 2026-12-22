## MODIFIED Requirements

### Requirement: A switch the core's end cut short is answered by the core that starts

The engine command SHALL answer a call that is run again (`Call.Again`) as `/engine` without a name is answered,
`Engine: <the engine the core runs on>` with the choices of the other engines, and SHALL NOT ask the node and SHALL
NOT send `Switching the engine to <name>.` for it. So the core that starts after a switch answers the call of the
switch, in its channel and at its address.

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

#### Scenario: Pipeline: The engine command answers a call run again with the engine and the choices
- **GIVEN** the engine command of a core on `claude` among `antigravity`, `claude` and `native`, whose switch
  records what it is asked
- **WHEN** the command runs with the word `claude` and `Again` true
- **THEN** the one reply is `Engine: claude` with the choices `antigravity` and `native`, and the switch is not
  asked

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
`command.Command` SHALL offer its `Name` and `Run`, which answers one `Call`: its identifier, its words, `Again`,
true of a call a core that ended began, and its `Reply`, which returns nothing. A command MAY offer
`command.Keeper`, whose `Keep` is given the words of a call before the journal and returns the words the journal
keeps. An error of `Run` SHALL be the command's failure, told to the owner; an error of `Keep` SHALL fail the
handing over. The port names no error.

#### Scenario: Pipeline: The node's error of a switch is told to the owner
- **GIVEN** the engine command of a core on `three`, whose switch fails with `boom`
- **WHEN** the command runs with the word `two`
- **THEN** it replies `Switching the engine to two.` and then `Engine not switched: boom`, and `Run` returns nil

## ADDED Requirements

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

## REMOVED Requirements

### Requirement: The engine command is the owner's and leaves no input

**Reason**: A command of the core is an input of the kind `command`: it stands in the journal with its words.
**Migration**: `The engine command is the owner's and the model is given nothing of it`.

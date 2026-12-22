## ADDED Requirements

### Requirement: A switch is kept and asked of the node

On a press of the owner on an engine's button, or on `/engine <name>`, the core SHALL keep the call (`Call.Keep`),
send `Switching the engine to <name>.` and ask the node named by `DUQ_NODE_NAME` to switch. A call that cannot be
kept SHALL fail the command, and the node SHALL be asked nothing. When the core already runs on the engine it SHALL
send `Engine: <name>`, keep nothing and ask nothing.

#### Scenario: Pipeline: The engine the core runs on is answered without the node
- **GIVEN** a core on `native`
- **WHEN** the owner sends `/engine native`, and presses the choice `engine:native`
- **THEN** each is answered `Engine: native`, the node is asked nothing, and no call is kept

#### Scenario: Pipeline: A switch whose call cannot be kept is not asked
- **GIVEN** the engine command of a core on `native`, and a call whose `Keep` returns the error `E`
- **WHEN** the command runs with the word `claude`
- **THEN** `Run` returns `E`, nothing is replied, and the switch is not asked

### Requirement: A switch the core's end cut short is answered by the core that starts

When the core's context ended while the node was asked, the command SHALL send nothing more and return nil, so
that its call stays kept. The core that then starts SHALL answer the kept call as it answers `/engine` without a
name, in the channel and at the address of the call: `Engine: <the engine it runs on>` with the choices of the
other engines. It SHALL NOT ask the node again.

#### Scenario: A press switches the engine
- **GIVEN** the production installation on `antigravity`, with `claude` signed in before
- **WHEN** the owner presses `claude` under the answer to `/engine`
- **THEN** the owner receives `Switching the engine to claude.` and then `Engine: claude` with the buttons
  `antigravity` and `native`
- **AND** `.env` on the server names `claude`, and the owner's next message is answered

#### Scenario: A name switches the engine
- **GIVEN** the production installation on `claude`
- **WHEN** the owner sends `/engine antigravity`
- **THEN** the owner receives `Switching the engine to antigravity.` and then `Engine: antigravity` with the
  buttons `claude` and `native`

#### Scenario: A message sent during a switch is answered by the new core
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine claude` and at once `hello`
- **THEN** the owner receives `Switching the engine to claude.`, `Engine: claude` once, and one answer to `hello`

#### Scenario: Pipeline: A switch cut short by the end of the core stays kept
- **GIVEN** the engine command of a core on `native`, whose switch returns only when its context ends
- **WHEN** the command runs with the word `claude`, and the context ends
- **THEN** the call was kept before the switch was asked, the one reply is `Switching the engine to claude.`, and
  `Run` returns nil

## MODIFIED Requirements

### Requirement: The engine command is the owner's and leaves no input

The core SHALL append no `input.received` of `/engine` or of a press on a choice, and the model SHALL NOT see
them. Of a switch the journal holds `command.kept` and `command.ended` alone, which hold no word of it. A
stranger's `/engine` SHALL get the stranger's reply; a press on a choice of anybody but the owner, and a press whose
identifier does not begin with `engine:`, SHALL be ignored.

#### Scenario: Pipeline: The engine command leaves the journal as it was
- **WHEN** the owner sends `/engine`, then `/engine native` to a core on `native`
- **THEN** the journal holds no event of them

#### Scenario: Pipeline: A stranger's engine command gets the stranger's reply
- **WHEN** a stranger sends `/engine claude`
- **THEN** the stranger is sent the stranger's reply, and the node is asked nothing

#### Scenario: Pipeline: A stranger's press and an unknown choice are ignored
- **WHEN** a stranger presses the choice `engine:claude`, and the owner presses the choice `other:1`
- **THEN** nobody is sent anything, the node is asked nothing, and both are accepted

### Requirement: What engine-command stores
The capability SHALL store, of a switch to another engine, the events `command.kept` and `command.ended` of its
call, never the engine asked for, and nothing else: no table, no row of its own, no secret. The engine an
installation runs on SHALL be kept in one place, `DUQ_ENGINE` of `.env` on the server, which `duq switch` rewrites;
the core SHALL hold it only as the value it was started with.

#### Scenario: The switched engine is kept in the configuration alone
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine claude`, and after `Engine: claude` the stack is restarted
- **THEN** `.env` names `claude`, the journal holds of the command one `command.kept` and one `command.ended`,
  neither of which names `claude`, and the core that starts answers `/engine` with `Engine: claude` and sends
  nothing by itself

### Requirement: The port command.Command answers through a reply that cannot fail
`command.Command` SHALL offer its `Name`, without its slash, and `Run`, which answers one `Call`. A `Call` carries
its identifier (`<channel>:<message id>`), its words, its `Reply`, which returns nothing, and its `Keep`; a `Reply`
carries a text, its choices and its plain line. An error of `Run` SHALL be the failure of the command, told to the
owner by the application; it SHALL NOT leave the message unaccepted. The port names no error.

#### Scenario: Pipeline: The node's error of a switch is told to the owner
- **GIVEN** the engine command of a core on `three`, whose switch fails with `boom`
- **WHEN** the command runs with the word `two`
- **THEN** it replies `Switching the engine to two.` and then `Engine not switched: boom`, and `Run` returns nil

## REMOVED Requirements

### Requirement: A press or a name switches the engine

**Reason**: A switch the core's end cut short was answered because its message stayed unconfirmed and the platform
delivered it again, which held the reception for the length of the switch. The reception now confirms the message
at once, and the journal keeps the call of a switch until its command returned.
**Migration**: `A switch is kept and asked of the node` and
`A switch the core's end cut short is answered by the core that starts`.

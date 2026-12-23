## MODIFIED Requirements

### Requirement: The port command.Command answers through a reply that cannot fail

`command.Command` SHALL offer `Name`, `Description` and `Run`, which answers one `Call`: its `ID`, `Words`, `Again`
(whether the call was already begun before a restart) and `Reply`, which returns nothing. A command MAY offer
`command.Keeper`. An error of `Run` SHALL be the command's failure, told to the owner and noted to the model; an error
of `Keep` SHALL fail the handing over.

#### Scenario: Pipeline: The node's error of a switch is told to the owner
- **GIVEN** the engine command of a core on `three`, whose switch fails with `boom`
- **WHEN** the command runs with the word `two`
- **THEN** it replies `Switching the engine to two.` and `Run` returns `the engine was not switched: boom`

#### Scenario: Pipeline: A repeated switch on the old engine does not ask the node again
- **GIVEN** the engine command of a core on `three`, whose switch fails with `boom`
- **WHEN** the command runs with the word `two` and `Again` true
- **THEN** the switch is not asked, nothing is replied, and `Run` returns
  `the engine was not switched: Duq was started again and runs on three`

### Requirement: What engine-command stores

The capability SHALL store, of each call, the `input.received` of the kind `command` the application appends for every
command, whose `words` hold the engine asked for, if any, with the events of its turn (`turn.started` appended before
`Run` so a restart knows it was begun), and nothing else: no table, no row of its own, no secret. The engine SHALL be
kept in `.env` alone.

#### Scenario: The switched engine is kept in the configuration alone
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine claude`, and after `Engine: claude` the stack is restarted
- **THEN** `.env` names `claude`, the journal holds of the command one `input.received` of the kind `command`
  whose turn is closed, and the core that starts answers `/engine` with `Engine: claude` and sends nothing by
  itself

### Requirement: A switch that fails is told in words of the owner

When the node answers with an error, `enginecommand.Run` SHALL return `the engine was not switched: <the error's text>`.
When the node answers that it switched and the core still runs, it SHALL return
`the engine was not switched: the stack was not started again`. When `Again` is true and the target differs from the
running engine, it SHALL return `the engine was not switched: Duq was started again and runs on <current>`.

#### Scenario: An unknown engine is refused in the chat
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine gpt`
- **THEN** the owner receives `Switching the engine to gpt.` and then a message that begins with
  `/engine failed: the engine was not switched:` and names `unknown engine "gpt"`
- **AND** the owner's next message is answered by `antigravity`

#### Scenario: A switch without the program that switches is refused in plain words
- **GIVEN** the production installation on `antigravity`, with `duq-node` stopped
- **WHEN** the owner sends `/engine claude`, and then `/engine antigravity`
- **THEN** the owner receives `Switching the engine to claude.`, then
  `/engine failed: the engine was not switched: the program on the server that switches the engine is not connected`,
  and then `Engine: antigravity` with its buttons

#### Scenario: Pipeline: The node's error is told
- **GIVEN** a core on `native` whose node fails with `boom`
- **WHEN** the owner sends `/engine claude`
- **THEN** the owner is sent `/engine failed: the engine was not switched: boom`

#### Scenario: Pipeline: A switch that did not restart the core is told
- **GIVEN** a core on `native` whose node answers that it switched
- **WHEN** the owner sends `/engine claude`
- **THEN** the owner is sent `/engine failed: the engine was not switched: the stack was not started again`

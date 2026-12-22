## MODIFIED Requirements

### Requirement: A switch is asked of the node

On a press of the owner on an engine's button, or on `/engine <name>`, the core SHALL send
`Switching the engine to <name>.` and ask the node named by `DUQ_NODE_NAME` to switch, whatever the name, the
engine the core runs on included. When the node answers that it switched and the core still runs on the engine
asked for, the core SHALL answer as it answers `/engine` without a name. When the core's context ended while the
node was asked, the command SHALL send nothing more and return nil.

#### Scenario: The engine Duq runs on is asked of the node
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine antigravity`, and then `hello`
- **THEN** the owner receives `Switching the engine to antigravity.`, then `Engine: antigravity` with the buttons
  `claude` and `native`, and then an answer to `hello`
- **AND** `.env` on the server names `antigravity`

#### Scenario: Pipeline: The engine the core runs on is asked of the node
- **GIVEN** the engine command of a core on `three` among `one`, `two` and `three`, whose switch records what it is
  asked and succeeds
- **WHEN** the command runs with the word `three` as the call `example:7`
- **THEN** the switch was asked once, for `three` with the identifier `example:7`
- **AND** the replies are `Switching the engine to three.` and then `Engine: three` with the choices `one` and
  `two`

#### Scenario: Pipeline: A switch cut short by the end of the core says nothing more
- **GIVEN** the engine command of a core on `native`, whose switch returns only when its context ends
- **WHEN** the command runs with the word `claude`, and the context ends
- **THEN** the one reply is `Switching the engine to claude.`, and `Run` returns nil

### Requirement: A switch that fails is told with its cause

When the node answers with an error or is not connected, the core SHALL send
`Engine not switched: <the error's text>` and keep running on its engine, for the engine it runs on as for any
other. When the node answers that it switched and the core still runs on another engine, the core SHALL send
`Engine not switched: the stack was not started again.`

#### Scenario: An unknown engine is refused in the chat
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine gpt`
- **THEN** the owner receives `Switching the engine to gpt.` and then a message that begins with
  `Engine not switched:` and names `unknown engine "gpt"`
- **AND** the owner's next message is answered by `antigravity`

#### Scenario: Pipeline: The node's error is told
- **GIVEN** a core on `native` whose node fails with `boom`
- **WHEN** the owner sends `/engine claude`
- **THEN** the owner is sent `Engine not switched: boom`

#### Scenario: Pipeline: A node that is not connected is told
- **GIVEN** a core on `native` with no node connected
- **WHEN** the owner sends `/engine claude`
- **THEN** the owner is sent `Engine not switched: node not connected`

#### Scenario: Pipeline: A switch that did not restart the core is told
- **GIVEN** a core on `native` whose node answers that it switched
- **WHEN** the owner sends `/engine claude`
- **THEN** the owner is sent `Engine not switched: the stack was not started again.`

#### Scenario: Pipeline: A switch to the engine the core runs on that fails is told
- **GIVEN** the engine command of a core on `three`, whose switch fails with `boom`
- **WHEN** the command runs with the word `three`
- **THEN** the replies are `Switching the engine to three.` and then `Engine not switched: boom`

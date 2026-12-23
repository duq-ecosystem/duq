# engine-command Specification

## Purpose

The owner sees the engine Duq runs on and switches it from the chat: `/engine` is a command of the core, in every
channel, and the switch itself is `duq switch`, run on the server by the node at the core's request.

## Requirements

### Requirement: The engine command shows the engine

To `/engine` of the owner without a name the core SHALL answer by itself, in the channel the command came from, with
`Engine: <the engine it runs on>`. In a channel with choice buttons the message SHALL carry one button for every
other engine adapter, labelled with its name; in a channel without them a second line SHALL name the command of
every other engine.

#### Scenario: The engine command shows the engine and the buttons
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine` in Telegram
- **THEN** the owner receives `Engine: antigravity` with the buttons `claude` and `native`

#### Scenario: Pipeline: A channel without buttons gets the commands as text
- **GIVEN** a core on `native` and a channel without choice buttons
- **WHEN** the owner sends `/engine`
- **THEN** the owner is sent `Engine: native` and the line `Switch: /engine antigravity, /engine claude`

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

### Requirement: The engine command is the owner's and leaves no input

The core SHALL append no `input.received` of `/engine` or of a press on a choice, and the model SHALL NOT see
them. Of each the journal holds `command.received` and `command.ended` alone, which hold no word of it. A
stranger's `/engine` SHALL get the stranger's reply; a press on a choice of anybody but the owner, and a press whose
identifier does not begin with `engine:`, SHALL be ignored and leave no event.

#### Scenario: Pipeline: The engine command leaves the journal as it was
- **WHEN** the owner sends `/engine`, then `/engine native` to a core on `native`
- **THEN** the journal holds no `input.received` of them, and no event that holds `native`

#### Scenario: Pipeline: A stranger's engine command gets the stranger's reply
- **WHEN** a stranger sends `/engine claude`
- **THEN** the stranger is sent the stranger's reply, and the node is asked nothing

#### Scenario: Pipeline: A stranger's press and an unknown choice are ignored
- **WHEN** a stranger presses the choice `engine:claude`, and the owner presses the choice `other:1`
- **THEN** nobody is sent anything, the node is asked nothing, both are accepted, and the journal holds no event of
  them

### Requirement: A channel sends messages with choices

A channel with choice buttons SHALL deliver a text with one button per choice and SHALL hand a press on one to the
core with the choice's identifier and the presser as its sender. Telegram SHALL carry the identifier in the callback
data as `ch:<identifier>` and SHALL treat the press as it treats a press on an approval button.

#### Scenario: Pipeline: Telegram sends the choices as one row of inline buttons
- **WHEN** the text `Engine: native` is sent with the choices `engine:claude` labelled `claude` and
  `engine:antigravity` labelled `antigravity`
- **THEN** one `sendRichMessage` carries the text and one row of two inline buttons with those labels and the callback
  data `ch:engine:claude` and `ch:engine:antigravity`

#### Scenario: Pipeline: Telegram hands a press on a choice to the core
- **WHEN** a callback query with the data `ch:engine:claude` arrives from a private chat
- **THEN** the core is handed an inbound with the choice `engine:claude` and the presser as its sender
- **AND** the callback query is answered after the core accepted it

### Requirement: The core is given the name of the server's node

The core SHALL read the name of the node it asks to switch from `DUQ_NODE_NAME` and SHALL NOT start without it. The
stack SHALL give the core the `DUQ_NODE_NAME` of `.env`.

#### Scenario: Pipeline: The core does not start without the node's name
- **WHEN** the core starts with no `DUQ_NODE_NAME` in its environment
- **THEN** it exits with a non-zero status and names `DUQ_NODE_NAME`

### Requirement: engine-command is built of these packages
The capability SHALL be built of `internal/command` (the port of a command of the core),
`internal/command/enginecommand` (the command `/engine`), the run of a command past the journal in `internal/agent`,
the choice buttons of `internal/channel`, the request `SwitchEngine` of `internal/nodes`, and `duq switch` of
`internal/install`, joined in `cmd/duq` alone. `enginecommand` SHALL import the standard library and
`internal/command` only, and only `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The engine command imports its port alone
- **WHEN** a file of `internal/command/enginecommand` imports `internal/nodes`, `internal/channel` or
  `internal/engine/registry`
- **THEN** the linter fails the pipeline

### Requirement: The engine command is given what it shows and how it switches
`enginecommand.New` SHALL be the one constructor, given the engine the core runs on, the names of the registered
adapters, sorted, and the switch, which `cmd/duq` makes of `nodes.SwitchEngine` and `DUQ_NODE_NAME`. The command
SHALL keep a copy of the names and SHALL call the switch with the call's identifier.

#### Scenario: Pipeline: The switch is asked with the identifier of its message
- **GIVEN** a core on `native` whose node records what it is asked
- **WHEN** the owner sends `/engine claude` in the message `telegram:7`
- **THEN** the node was asked once, for the engine `claude` with the request identifier `telegram:7`

### Requirement: What engine-command stores
The capability SHALL store, of each call, the events `command.received` and `command.ended` the application
appends for every command, never the engine asked for, and nothing else: no table, no row of its own, no secret.
The engine an installation runs on SHALL be kept in one place, `DUQ_ENGINE` of `.env` on the server, which
`duq switch` rewrites; the core SHALL hold it only as the value it was started with.

#### Scenario: The switched engine is kept in the configuration alone
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine claude`, and after `Engine: claude` the stack is restarted
- **THEN** `.env` names `claude`, the journal holds of the command one `command.received` and one
  `command.ended`, neither of which names `claude`, and the core that starts answers `/engine` with
  `Engine: claude` and sends nothing by itself

### Requirement: The configuration of engine-command
The core SHALL read `DUQ_NODE_NAME` (string; refused when empty), the node it asks to switch, and `DUQ_ENGINE`
(`engine-native`), the engine it shows. The names of the other engines are no variable: they are the registry's.
None has a default in code.

#### Scenario: Pipeline: The choices are the registered adapters without the running one
- **GIVEN** a core on `claude`
- **WHEN** the owner sends `/engine`
- **THEN** the reply's choices are `antigravity` and `native`, in this order

### Requirement: The libraries of engine-command
`internal/command` and `internal/command/enginecommand` SHALL use the standard library alone. The buttons are the
channel adapter's, the request to the node is the node link's, and the rewriting of `.env` and the restart of the
stack are `duq switch`'s: the command SHALL repeat none of them.

#### Scenario: Pipeline: The command's packages use no library
- **WHEN** a file of `internal/command` or of `internal/command/enginecommand` imports a module other than this one
- **THEN** the linter fails the pipeline

### Requirement: The port command.Command answers through a reply that cannot fail
`command.Command` SHALL offer its `Name`, without its slash, and `Run`, which answers one `Call`: its identifier
(`<channel>:<message id>`), its words and its `Reply`, which returns nothing. A command MAY offer
`command.Resumer`, whose `Resume` answers a call without words that the core's end cut short. An error of `Run` or
of `Resume` SHALL be the failure of the command, told to the owner by the application. The port names no error.

#### Scenario: Pipeline: The node's error of a switch is told to the owner
- **GIVEN** the engine command of a core on `three`, whose switch fails with `boom`
- **WHEN** the command runs with the word `two`
- **THEN** it replies `Switching the engine to two.` and then `Engine not switched: boom`, and `Run` returns nil

### Requirement: A text with choices is one message
Telegram SHALL send a text with choices as one message, by one `sendRichMessage` of the text, Markdown with its line
breaks made hard as an answer's are, with the row of buttons under it. A text that fits the message SHALL be shown
whole.

#### Scenario: The owner reads the engines offered in one message
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the owner sends `/engine`
- **THEN** the owner receives one message that names the running engine, with one button per other engine under it,
  and pressing a button switches the engine

### Requirement: A text with choices that does not fit is cut with a mark
A text with choices that does not fit its message SHALL be shown from its beginning up to what the message holds
within 32768 UTF-16 code units, never cut inside a surrogate pair, and SHALL end with the paragraph `Text cut to fit
one message; characters not shown: <n>`, the characters of the Markdown after the cut. The cut SHALL be the one an
approval card's arguments are cut by.

#### Scenario: Pipeline: A text with choices that does not fit is one message that says how much is not shown
- **GIVEN** a Telegram channel talking to a transport of the test, and a text of 40 lines of 1000 letters `a`, each
  ended by a line break, 40118 characters once its line breaks are made hard
- **WHEN** `SendChoices` is called with that text and the choice `engine:claude` labelled `claude`
- **THEN** it posts one `sendRichMessage` whose Markdown is the first 32710 characters of the text with its hard
  line breaks, a paragraph break and `Text cut to fit one message; characters not shown: 7408`, with the button
  `claude` (`ch:engine:claude`) under it

#### Scenario: Pipeline: A cut of a text with choices never falls inside a surrogate pair
- **GIVEN** a text of the letter `a` and 20000 characters `🗑`, two UTF-16 code units each
- **WHEN** `SendChoices` is called with that text
- **THEN** it posts one `sendRichMessage` whose Markdown is `a`, the first 16354 characters `🗑`, a paragraph break
  and `Text cut to fit one message; characters not shown: 3646`

### Requirement: A command of the core says what it does

`command.Command` SHALL offer `Description`, one line that says what the command does, beside its `Name`. The lines
SHALL be: of `connect`, `Find an MCP server and connect it`; of `connectors`,
`List the connected servers, remove one, set its tools`; of `key`, `Give a server the key it waits for`; of
`engine`, `Show the engine I run on, or switch it`.

#### Scenario: The owner reads what a command does beside its name
- **GIVEN** the production installation
- **WHEN** the owner opens the menu of the bot in Telegram
- **THEN** `/engine` is shown with `Show the engine I run on, or switch it`, and `/key` with
  `Give a server the key it waits for`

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

### Requirement: A switch the core's end cut short is answered by the core that starts

The engine command SHALL offer `command.Resumer`: `Resume` SHALL answer as `/engine` without a name is answered,
`Engine: <the engine the core runs on>` with the choices of the other engines, and SHALL NOT ask the node. So the
core that starts after a switch answers the call of the switch, in its channel and at its address.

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
- **THEN** the owner receives `Switching the engine to claude.`, `Engine: claude` once, and then one answer to
  `hello`

#### Scenario: Pipeline: The engine command resumes with the engine and the choices
- **GIVEN** the engine command of a core on `claude` among `antigravity`, `claude` and `native`, whose switch
  records what it is asked
- **WHEN** `Resume` is called with a call without words
- **THEN** the reply is `Engine: claude` with the choices `antigravity` and `native`, and the switch is not asked

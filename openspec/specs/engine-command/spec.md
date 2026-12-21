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

### Requirement: A press or a name switches the engine

On a press of the owner on an engine's button, or on `/engine <name>`, the core SHALL send
`Switching the engine to <name>.` and ask the node named by `DUQ_NODE_NAME` to switch. The core that then starts on
the engine SHALL send `Engine: <name>`. When the core already runs on the engine it SHALL send `Engine: <name>` and
ask nothing.

#### Scenario: A press switches the engine
- **GIVEN** the production installation on `antigravity`, with `claude` signed in before
- **WHEN** the owner presses `claude` under the answer to `/engine`
- **THEN** the owner receives `Switching the engine to claude.` and then `Engine: claude`
- **AND** `.env` on the server names `claude`, and the owner's next message is answered

#### Scenario: A name switches the engine
- **GIVEN** the production installation on `claude`
- **WHEN** the owner sends `/engine antigravity`
- **THEN** the owner receives `Switching the engine to antigravity.` and then `Engine: antigravity`

#### Scenario: Pipeline: The engine the core runs on is answered without the node
- **GIVEN** a core on `native`
- **WHEN** the owner sends `/engine native`, and presses the choice `engine:native`
- **THEN** each is answered `Engine: native`, and the node is asked nothing

#### Scenario: Pipeline: A switch cut short by the end of the core stays unconfirmed
- **GIVEN** a core on `native` whose node answers no request
- **WHEN** the owner sends `/engine claude` and the core's context ends
- **THEN** the owner was sent `Switching the engine to claude.`, and the message is not accepted

### Requirement: A switch that fails is told with its cause

When the node answers with an error or is not connected, the core SHALL send
`Engine not switched: <the error's text>` and keep running on its engine. When the node answers that it switched and
the core still runs, the core SHALL send `Engine not switched: the stack was not started again.`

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

### Requirement: The engine command is the owner's and leaves no input

The core SHALL NOT append `/engine` or a press on a choice to the journal, and the model SHALL NOT see them. A
stranger's `/engine` SHALL get the stranger's reply; a press on a choice of anybody but the owner, and a press whose
identifier does not begin with `engine:`, SHALL be ignored.

#### Scenario: Pipeline: The engine command leaves the journal as it was
- **WHEN** the owner sends `/engine`, then `/engine native` to a core on `native`
- **THEN** the journal holds no `input.received` of them

#### Scenario: Pipeline: A stranger's engine command gets the stranger's reply
- **WHEN** a stranger sends `/engine claude`
- **THEN** the stranger is sent the stranger's reply, and the node is asked nothing

#### Scenario: Pipeline: A stranger's press and an unknown choice are ignored
- **WHEN** a stranger presses the choice `engine:claude`, and the owner presses the choice `other:1`
- **THEN** nobody is sent anything, the node is asked nothing, and both are accepted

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

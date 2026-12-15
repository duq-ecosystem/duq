## ADDED Requirements

### Requirement: The owner starts a new conversation
For a message of the owner in the owner's private chat whose text is exactly `/new`, the core SHALL forget the engine
session of the chat and answer `New conversation started.`, without running a turn on the node. Turns of messages
that arrived before it SHALL finish in the old session first; turns of later messages SHALL run in a new session.

#### Scenario: New conversation does not see the earlier messages
- **GIVEN** the owner has sent `one` and got the answer
- **WHEN** the owner sends `/new`, and then `!history`
- **THEN** the Telegram double records `New conversation started.` and then `echo: ` followed by nothing

#### Scenario: New conversation waits for the running turn
- **GIVEN** the owner has sent `!hold a` and the engine double has received it
- **WHEN** the owner sends `/new` and then `!history`, and the test releases `a`
- **THEN** the Telegram double records `echo: !hold a`, then `New conversation started.`, then `echo: ` followed by
  nothing

#### Scenario: New conversation starts while the node is away
- **GIVEN** a running core and no node
- **WHEN** the owner sends `/new`
- **THEN** the Telegram double records `New conversation started.`

#### Scenario: Text that only begins with the command goes to the model
- **WHEN** the owner sends `one`, then `/new please`, then `!history`
- **THEN** the second answer is `echo: /new please`
- **AND** the third answer is `echo: one|/new please`

### Requirement: The command is in the bot's menu
Before it asks Telegram for the first update, the core SHALL set the bot's command list (`setMyCommands`) to the single
command `new` with the description `Start a new conversation`. A failed call SHALL be logged with `"level":"ERROR"`
and `"msg":"telegram command registration failed"` and repeated until it succeeds; polling starts after it.

#### Scenario: Core registers its command
- **WHEN** the core is started, the owner sends `one`, and the answer arrives
- **THEN** the Telegram double has recorded one `setMyCommands` whose commands are exactly `new` with the description
  `Start a new conversation`

#### Scenario: Command registration is repeated after a Telegram error
- **GIVEN** a Telegram double that answers the first `setMyCommands` with HTTP 500
- **WHEN** the core is started, the owner sends `one`, and the answer arrives
- **THEN** the core's standard output contains a JSON line with `msg` equal to
  `telegram command registration failed`
- **AND** the Telegram double has recorded one successful `setMyCommands`

## ADDED Requirements

### Requirement: The commands of the core are the menu of a channel

At its start the core SHALL make the commands it answers by itself, each with its name and the line that says what
it does, in the order the composition root gives them, all the commands every channel with a menu of commands
offers; a channel without a menu SHALL be asked nothing. A command the core does not answer SHALL NOT stay in the
menu. A menu the platform does not take SHALL stop the start with the error
`the menu of the channel <name>: <the platform's error>`.

#### Scenario: The bot's menu shows the commands of the core and no other
- **GIVEN** the production installation, whose bot showed `/approve` and `/pair` in its menu
- **WHEN** the core has started and the owner opens the menu of the bot in Telegram
- **THEN** the menu shows `/connect`, `/connectors`, `/key` and `/engine`, each with its line, and neither
  `/approve` nor `/pair`

#### Scenario: Pipeline: The start shows the commands of the core in a channel with a menu
- **GIVEN** an agent with the commands `probe` and `engine` and a channel in memory with a menu
- **WHEN** the agent starts
- **THEN** the channel offers `probe` and `engine`, in that order, each with its description, and nothing else

#### Scenario: Pipeline: A menu the platform does not take stops the start
- **GIVEN** an agent with a channel in memory `example` with a menu, whose platform fails every call with `E`
- **WHEN** the agent starts
- **THEN** the start fails with `the menu of the channel example: E`

## ADDED Requirements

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

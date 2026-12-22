## MODIFIED Requirements

### Requirement: The configuration of telegram-text-turn
`internal/agent` SHALL read no variable: `cmd/duq` reads `DUQ_DEFAULT_CHANNEL`, a string, and gives it as
`Parts.DefaultChannel`. The core SHALL refuse it when it is absent or empty, by the reader of
`internal/environment`, and when no channel adapter has that name, with
`DUQ_DEFAULT_CHANNEL: unknown channel "<name>": one of <the names, sorted>`. It has no default in code.

#### Scenario: Pipeline: An unknown default channel stops the core
- **GIVEN** `DUQ_DEFAULT_CHANNEL=nothing`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains
  `DUQ_DEFAULT_CHANNEL: unknown channel "nothing": one of telegram`

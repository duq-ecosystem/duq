## MODIFIED Requirements

### Requirement: Core reads three Telegram variables and its engine configuration
The core SHALL read the three `DUQ_TELEGRAM_*` variables and `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`,
`DUQ_ENGINE_DIR` at start. If one is absent, empty, or invalid, `DUQ_ENGINE` names no adapter, an engine path is not
absolute, `DUQ_ENGINE_DIR` cannot be created, or Telegram rejects the kept token, the core SHALL write one line
`duq: <error>` to standard error and exit with code 1; the error names the variable or the channel's credential.

#### Scenario: Telegram variable absent
- **GIVEN** an environment without `DUQ_TELEGRAM_API_URL`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_TELEGRAM_API_URL`

#### Scenario: Telegram rejects the token
- **GIVEN** a store of secrets holding, for the channel `telegram`, a token of the bot's format that Telegram rejects
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and names the credential of
  the channel `telegram`

#### Scenario: Unknown engine name
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains `DUQ_ENGINE`

#### Scenario: Engine directory is relative
- **GIVEN** `DUQ_ENGINE_DIR=work`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_DIR`

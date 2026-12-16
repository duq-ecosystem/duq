## MODIFIED Requirements

### Requirement: Core reads its Telegram and engine configuration
The core SHALL read the four `DUQ_TELEGRAM_*` variables and `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`,
`DUQ_ENGINE_DIR` at start. If one is absent, empty, or invalid, `DUQ_ENGINE` names no adapter, an engine path is not
absolute, `DUQ_ENGINE_DIR` cannot be created, or Telegram rejects the token, the core SHALL write one line
`duq: <error>` to standard error and exit with code 1; the error names the variable.

#### Scenario: Telegram variable absent
- **GIVEN** an environment without `DUQ_TELEGRAM_BOT_TOKEN`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_TELEGRAM_BOT_TOKEN`

#### Scenario: Owner identifier is not a number
- **GIVEN** `DUQ_TELEGRAM_OWNER_ID=me`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_TELEGRAM_OWNER_ID`

#### Scenario: Telegram rejects the token
- **GIVEN** a Telegram double that answers every call with HTTP 401
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_TELEGRAM_BOT_TOKEN`

#### Scenario: Unknown engine name
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains `DUQ_ENGINE`

#### Scenario: Engine directory is relative
- **GIVEN** `DUQ_ENGINE_DIR=work`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_DIR`

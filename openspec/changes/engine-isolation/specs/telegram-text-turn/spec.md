## MODIFIED Requirements

### Requirement: Core reads three Telegram variables and its engine configuration
The core SHALL read the three `DUQ_TELEGRAM_*` variables and `DUQ_ENGINE` at start, and `DUQ_ENGINE_ADDR` for an
engine with a runtime; `duq engine` SHALL read `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND` and `DUQ_ENGINE_DIR`. If one is
absent or invalid, or Telegram rejects the kept token, the program SHALL write one line `duq: <error>` to standard
error and exit with code 1; the error names the variable or the channel's credential.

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
- **WHEN** the core is started, and `duq engine` is started
- **THEN** each exits with code 1 and standard error is one line that starts with `duq: ` and contains `DUQ_ENGINE`

#### Scenario: Engine directory is relative
- **GIVEN** `DUQ_ENGINE=claude` and `DUQ_ENGINE_DIR=work`
- **WHEN** `duq engine` is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_DIR`

#### Scenario: Pipeline: Engine address absent
- **GIVEN** `DUQ_ENGINE=claude` and an environment without `DUQ_ENGINE_ADDR`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_ADDR`

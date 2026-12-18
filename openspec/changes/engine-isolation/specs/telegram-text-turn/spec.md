## MODIFIED Requirements

### Requirement: Core reads three Telegram variables and its engine configuration
The gateway SHALL read the `DUQ_TELEGRAM_*` variables of `.env.example` and `DUQ_ENGINE` at start, and `duq-engine`
SHALL read `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR`. If one is absent or invalid, names no adapter, is
not an absolute path or cannot be created, or Telegram rejects the kept token, the program SHALL write one line
`<program>: <error>` to standard error and exit with code 1, naming the variable or the channel's credential. The
core SHALL read none of them.

#### Scenario: Telegram variable absent
- **GIVEN** an environment without `DUQ_TELEGRAM_API_URL`
- **WHEN** the gateway is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq-gateway: ` and contains
  `DUQ_TELEGRAM_API_URL`

#### Scenario: Telegram rejects the token
- **GIVEN** a store of secrets holding, for the channel `telegram`, a token of the bot's format that Telegram rejects
- **WHEN** the gateway is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq-gateway: ` and names the
  credential of the channel `telegram`

#### Scenario: Unknown engine name
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** the gateway is started, and `duq-engine` is started
- **THEN** each exits with code 1 and its standard error is one line that starts with the program's name and `: ` and
  contains `DUQ_ENGINE`

#### Scenario: Engine directory is relative
- **GIVEN** `DUQ_ENGINE=claude` and `DUQ_ENGINE_DIR=work`
- **WHEN** `duq-engine` is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_DIR`

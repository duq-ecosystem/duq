## MODIFIED Requirements

### Requirement: The installer offers the engines

Without an engine name the installer SHALL list every engine adapter by number and name and ask for a number. The
provider's address SHALL be the one the chosen adapter names. `.env` SHALL hold no model.

#### Scenario: Install offers the engine adapters
- **WHEN** the installer needs the engine and `1` is entered
- **THEN** it has printed `1) antigravity`, `2) claude` and `3) native`
- **AND** `.env` holds `DUQ_ENGINE=antigravity` and no `DUQ_ENGINE_MODEL`

#### Scenario: Unknown engine choice is asked again
- **WHEN** `7` is entered where three engines are offered, and then `1`
- **THEN** the installer asks again, and `.env` holds the first engine

#### Scenario: Install writes the address of the chosen engine
- **WHEN** the installer needs the engine and `3` is entered
- **THEN** `.env` holds `DUQ_ENGINE=native` and `DUQ_ENGINE_URL=https://api.deepseek.com`

#### Scenario: Install sets the Claude engine up
- **GIVEN** an empty install directory and no runtime on the machine
- **WHEN** the installer needs the engine and `2` is entered
- **THEN** the installer of the Claude CLI has run once
- **AND** `.env` holds `DUQ_ENGINE=claude`, an empty `DUQ_ENGINE_URL`, and a `DUQ_ENGINE_RUNTIME` that names the
  installed executable

### Requirement: The install command switches the engine
When the environment of the installer names an engine other than the one of the existing `.env`, the installer SHALL
write that engine and SHALL take the provider's address and the runtime anew from its adapter. Every other
value SHALL be kept.

#### Scenario: Install switches an installation to another engine
- **GIVEN** an install directory whose `.env` holds the engine `antigravity` with its runtime
- **WHEN** `duq install` runs with `DUQ_ENGINE=native` in its environment
- **THEN** `.env` holds `DUQ_ENGINE=native`, `DUQ_ENGINE_URL=https://api.deepseek.com` and
  `DUQ_ENGINE_RUNTIME=/dev/null`
- **AND** the bot token, the owner and the database password are the ones it held

#### Scenario: Same engine in the environment changes nothing
- **GIVEN** an install directory whose `.env` holds the engine `antigravity` and the runtime path `/opt/agy`, an
  executable file
- **WHEN** `duq install` runs with `DUQ_ENGINE=antigravity` in its environment
- **THEN** `.env` holds `DUQ_ENGINE_RUNTIME=/opt/agy`

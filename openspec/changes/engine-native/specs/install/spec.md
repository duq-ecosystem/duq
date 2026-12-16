## MODIFIED Requirements

### Requirement: The installer offers the engines

Without an engine name the installer SHALL list every engine adapter by number and name and ask for a number. The
model and the provider's address SHALL be the ones the chosen adapter names.

#### Scenario: Install offers the engine adapters
- **WHEN** the installer needs the engine and `1` is entered
- **THEN** it has printed `1) antigravity` and `2) native`
- **AND** `.env` holds `DUQ_ENGINE=antigravity` and the model of that adapter

#### Scenario: Unknown engine choice is asked again
- **WHEN** `7` is entered where two engines are offered, and then `1`
- **THEN** the installer asks again, and `.env` holds the first engine

#### Scenario: Install writes the address of the chosen engine
- **WHEN** the installer needs the engine and `2` is entered
- **THEN** `.env` holds `DUQ_ENGINE=native`, `DUQ_ENGINE_MODEL=deepseek-flash` and
  `DUQ_ENGINE_URL=https://api.deepseek.com`

### Requirement: The installer installs the engine runtime

When the engine adapter names a runtime and `DUQ_ENGINE_RUNTIME` names no executable file, the installer SHALL run
the installer of that runtime and SHALL write the path of the installed executable into `.env`. A runtime that is
installed SHALL NOT be installed again. For an adapter that names no runtime the installer SHALL install nothing and
SHALL write `DUQ_ENGINE_RUNTIME=/dev/null`.

#### Scenario: Install installs a missing runtime
- **GIVEN** no runtime on the machine
- **WHEN** `duq install` runs
- **THEN** the runtime's installer has run once, and `DUQ_ENGINE_RUNTIME` names the executable it installed

#### Scenario: Installed runtime is not installed again
- **GIVEN** `DUQ_ENGINE_RUNTIME` names an executable file
- **WHEN** `duq install` runs
- **THEN** the runtime's installer has not run

#### Scenario: Runtime installer that leaves no executable fails the install
- **GIVEN** a runtime installer that exits with 0 and installs nothing
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status, names the missing executable, and has not started the stack

#### Scenario: Engine without a runtime installs none
- **GIVEN** an empty install directory and no runtime on the machine
- **WHEN** `duq install` runs and the engine `native` is chosen
- **THEN** no runtime installer has run, and `.env` holds `DUQ_ENGINE_RUNTIME=/dev/null`

## ADDED Requirements

### Requirement: The install command switches the engine
When the environment of the installer names an engine other than the one of the existing `.env`, the installer SHALL
write that engine and SHALL take the model, the provider's address and the runtime anew from its adapter. Every other
value SHALL be kept.

#### Scenario: Install switches an installation to another engine
- **GIVEN** an install directory whose `.env` holds the engine `antigravity` with its model and runtime
- **WHEN** `duq install` runs with `DUQ_ENGINE=native` in its environment
- **THEN** `.env` holds `DUQ_ENGINE=native`, `DUQ_ENGINE_MODEL=deepseek-flash`,
  `DUQ_ENGINE_URL=https://api.deepseek.com` and `DUQ_ENGINE_RUNTIME=/dev/null`
- **AND** the bot token, the owner and the database password are the ones it held

#### Scenario: Same engine in the environment changes nothing
- **GIVEN** an install directory whose `.env` holds the engine `antigravity` and the model `m-1`
- **WHEN** `duq install` runs with `DUQ_ENGINE=antigravity` in its environment
- **THEN** `.env` holds `DUQ_ENGINE_MODEL=m-1`

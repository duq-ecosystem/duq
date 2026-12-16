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

### Requirement: The installer signs the engine in

Before it starts the core the installer SHALL start the database and ask the engine whether it is signed in and, when it is not, SHALL run
the engine's sign-in on its own terminal. `duq login --status` SHALL exit with 0 when the runtime is signed in and
with 1 when it is not.

#### Scenario: Install signs a signed-out engine in
- **GIVEN** a signed-out runtime
- **WHEN** `duq install` runs
- **THEN** it has run the sign-in in the core's container, with the database started, before it started the core

#### Scenario: Signed-in engine is not signed in again
- **GIVEN** a signed-in runtime
- **WHEN** `duq install` runs
- **THEN** it has not run the sign-in

#### Scenario: Failed sign-in fails the install
- **GIVEN** a sign-in that exits with a non-zero status
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status and has not started the stack

#### Scenario: Login status of a signed-in runtime
- **GIVEN** a signed-in runtime
- **WHEN** `duq login --status` runs
- **THEN** it exits with 0

#### Scenario: Login status of a signed-out runtime
- **GIVEN** a signed-out runtime
- **WHEN** `duq login --status` runs
- **THEN** it exits with 1 and prints nothing to standard error

## ADDED Requirements

### Requirement: One command switches the engine

`duq switch <engine>`, run from the install directory, SHALL write the engine into `.env` with the Compose profile,
the provider's address and the runtime's path of its adapter, keep every other value, and start the stack on it. It
SHALL ask nothing, SHALL NOT sign an engine in and SHALL NOT touch the node, `compose.yaml` or the image. What the
engines keep of their sign-ins SHALL stay as it was.

#### Scenario: A switch to another engine and back needs no sign-in
- **GIVEN** the production installation on `antigravity`, with `claude` and `native` signed in before
- **WHEN** `duq switch claude`, `duq switch native` and `duq switch antigravity` are run on the server in turn, and the
  owner writes to Duq in Telegram after each
- **THEN** each command exits with 0, prints `Engine: <name>` last and asks nothing
- **AND** the owner's message is answered each time, and `.env` names the engine of the last command

#### Scenario: Pipeline: A switch to an engine with a runtime writes its variables
- **GIVEN** an install directory whose `.env` holds the engine `native`, and an executable file at
  `<home>/.local/bin/claude`
- **WHEN** the configuration of a switch to `claude` is computed
- **THEN** it holds `DUQ_ENGINE=claude`, `COMPOSE_PROFILES=runtime`, an empty `DUQ_ENGINE_URL` and
  `DUQ_ENGINE_RUNTIME=<home>/.local/bin/claude`
- **AND** every other variable holds the value it held

#### Scenario: Pipeline: A switch to an engine without a runtime writes its variables
- **GIVEN** an install directory whose `.env` holds the engine `claude` with its runtime
- **WHEN** the configuration of a switch to `native` is computed
- **THEN** it holds `DUQ_ENGINE=native`, an empty `COMPOSE_PROFILES`, `DUQ_ENGINE_URL=https://api.deepseek.com` and
  `DUQ_ENGINE_RUNTIME=/dev/null`

#### Scenario: Pipeline: A switch to the engine of the installation changes nothing
- **GIVEN** an install directory whose `.env` holds the engine `claude`
- **WHEN** the configuration of a switch to `claude` is computed
- **THEN** it reports no change

### Requirement: A switch that cannot be made changes nothing

`duq switch` SHALL end with a non-zero exit status and leave `.env` as it was when the engine is not one of the
engine adapters, when the install directory holds no `.env`, or when the runtime of the engine is not an executable
file at the path its installer puts it at. It SHALL name the cause, and for a missing runtime the install command
that installs it. It SHALL NOT install a runtime.

#### Scenario: Pipeline: An unknown engine is refused with the names of the engines
- **WHEN** the configuration of a switch to `gpt` is computed
- **THEN** it fails with `unknown engine "gpt": one of antigravity, claude, native`

#### Scenario: Pipeline: A missing runtime is refused with the install command
- **GIVEN** an install directory whose `.env` holds the engine `native`, and no file at `<home>/.local/bin/claude`
- **WHEN** the configuration of a switch to `claude` is computed
- **THEN** it fails with
  `the runtime of claude is not installed at <home>/.local/bin/claude: run the install command with DUQ_ENGINE=claude`

#### Scenario: Pipeline: A directory without an installation is refused
- **GIVEN** a directory without `.env`
- **WHEN** the configuration of a switch to `native` is computed
- **THEN** it fails and names the missing `.env`

#### Scenario: Pipeline: A switch without its one argument prints the usage
- **WHEN** `duq switch` runs with no argument, and with two
- **THEN** each exits with the status 2 and prints `usage: duq switch <engine>`

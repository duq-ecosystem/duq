## MODIFIED Requirements

### Requirement: One command switches the engine

`duq switch <engine>` SHALL write the new configuration to `.env.next` (mode `0600`), start the stack with
`--env-file <dir>/.env.next`, and only once the stack is healthy rename `.env.next` over `.env` and print
`Engine: <name>`. It SHALL ask nothing, SHALL NOT sign an engine in, and SHALL NOT touch the node, `compose.yaml` or
the image. What the engines keep of their sign-ins SHALL stay as it was.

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

#### Scenario: Pipeline: Starting from .env.next and renaming over .env keeps container IDs unchanged
- **GIVEN** a stack started on the real Docker Compose with `--env-file <dir>/.env.next`
- **WHEN** `.env.next` is renamed over `.env` and `up -d` runs with `--env-file <dir>/.env`
- **THEN** the container IDs are unchanged

### Requirement: A switch that cannot be made changes nothing

`duq switch` SHALL end with a non-zero exit status and leave `.env` as it was when the engine is unknown, `.env` is
missing, the runtime is not installed, or the new stack fails to start. When the new stack fails to start, it SHALL
remove `.env.next`, restart the stack from `.env` on the old engine, join any rollback error to the first error, and
print nothing. It SHALL NOT install a runtime.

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

#### Scenario: Pipeline: A switch whose stack fails to start leaves .env unchanged and restarts the old engine
- **GIVEN** an installation on `vendor` whose stack fails to start on `.env.next` with `boom`
- **WHEN** it is switched to `provider`
- **THEN** it fails with `boom`, `.env` still holds `vendor`, `.env.next` does not exist, the stack was restarted from
  `.env` on `vendor`, and `Engine: provider` is not printed

#### Scenario: Pipeline: A rollback start error is joined to the first error
- **GIVEN** an installation on `vendor` whose stack fails on `.env.next` with `boom` and on `.env` with `rollback`
- **WHEN** it is switched to `provider`
- **THEN** the returned error matches both `boom` and `rollback`, `.env` is unchanged, and `.env.next` does not exist

### Requirement: A switch run again starts the stack

`duq switch` to the engine `.env` already names SHALL leave `.env` as it is and start the stack from `.env`. It SHALL
print `Engine: <name>` only once the stack has started.

#### Scenario: A switch to the engine that runs starts nothing anew
- **GIVEN** the production installation on an engine
- **WHEN** `duq switch` to that engine is run on the server
- **THEN** it exits with 0 and prints `Engine: <name>` last, and the containers of the stack are those of before

#### Scenario: Pipeline: A switch to the engine of the installation starts the stack alone
- **GIVEN** an install directory whose `.env` holds the engine `claude`
- **WHEN** the installation is switched to `claude`
- **THEN** the stack is started from `.env`, and `.env` is as it was

#### Scenario: Pipeline: A switch whose stack did not start goes on when it is run again
- **GIVEN** an installation on `vendor` whose stack fails to start on `.env.next` with `boom`
- **WHEN** it is switched to `provider` twice
- **THEN** each switch starts from `.env.next`, fails with `boom`, removes `.env.next`, restarts from `.env` on `vendor`,
  and prints nothing

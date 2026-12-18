## MODIFIED Requirements

### Requirement: The installer writes the configuration

`duq install` SHALL write `compose.yaml` and `.env` into the install directory. `.env` holds exactly the variables of
`.env.example`, in its order. The value of a variable is, in this order of preference: its value in an existing
`.env`; its value in the environment of the installer; what the installer finds out; its value in `.env.example`.
The installer SHALL generate `DUQ_STORE_KEY` when no existing `.env` holds it, and SHALL keep an existing one. `.env`
SHALL hold no credential of a channel.

#### Scenario: Existing configuration is kept
- **GIVEN** an install directory whose `.env` holds every variable, and one variable that `.env.example` does not have
- **WHEN** `duq install` runs with an empty standard input
- **THEN** it asks nothing and exits with 0
- **AND** `.env` holds the same values and no longer holds the extra variable

#### Scenario: Values of the environment are not asked
- **GIVEN** an empty install directory and the default channel, its credential, the engine and the runtime path in the
  environment
- **WHEN** `duq install` runs with an empty standard input
- **THEN** it asks nothing, `.env` holds those values except the credential, and the store of secrets holds the
  credential

#### Scenario: Database password is generated
- **GIVEN** an empty install directory
- **WHEN** `duq install` has run twice, each in its own directory
- **THEN** each `.env` holds a `DUQ_POSTGRES_PASSWORD` of 32 hexadecimal digits, and the two differ

#### Scenario: Pipeline: The store key is generated once
- **GIVEN** an empty install directory
- **WHEN** `duq install` has written `.env`, and then runs again there
- **THEN** `.env` holds a `DUQ_STORE_KEY` of 64 hexadecimal digits, the same after the second run

#### Scenario: Configuration is readable by root only
- **WHEN** `duq install` has written `.env`
- **THEN** the file's permissions are `0600`

### Requirement: On a terminal the installer shows a styled dialogue
When its standard input and its standard output are both terminals, the installer SHALL show, top to bottom: the
wordmark `Duq` in the accent colour and the dim line `Personal AI assistant. Setting up this server.`; the menu
`Channel` (arrow keys and Enter); the menu `Engine`; its steps, and after the step `Database and bus` the chosen
channel's credential field, when the store keeps no credential the platform accepts; and `✓ Duq is installed.` with
the channel's dim closing line.

#### Scenario: Install on a terminal shows the styled dialogue
- **GIVEN** the production installation
- **WHEN** the install command of `README.md` is run as root on a terminal of the production server
- **THEN** the terminal shows the wordmark `Duq`, `✓ Database and bus`, `✓ Starting Duq`, `✓ Node` and
  `✓ Duq is installed.`, and no line of Docker Compose or of `docker pull`

#### Scenario: Pipeline: Arrow-down and Enter choose the second engine
- **GIVEN** the styled engine menu on a terminal with the options `antigravity`, `claude` and `native`
- **WHEN** arrow-down and Enter are pressed
- **THEN** the answer is `claude`

#### Scenario: Pipeline: Ctrl-C at the token field ends the installer
- **GIVEN** `duq install` on a terminal, showing the wordmark and, after `✓ Database and bus`, the credential field of
  the chosen channel
- **WHEN** Ctrl-C is pressed
- **THEN** it exits with 130, standard error ends with `duq: interrupted`, and the terminal is restored

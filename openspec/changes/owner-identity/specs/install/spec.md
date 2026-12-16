## REMOVED Requirements

### Requirement: Every channel adapter names its owner
**Reason**: A channel adapter no longer knows who the owner is; the owner and the owner's address in each channel are
kept in the database.
**Migration**: The core takes the owner's address from the owner's account of the channel
(`Duq greets its owner at its first start`).

### Requirement: The installer finds the bot and takes its first sender as the owner
**Reason**: The owner is no longer the first sender written into `.env` as `DUQ_TELEGRAM_OWNER_ID`; the owner is paired
by a code and kept in the database.
**Migration**: Replaced by `The installer finds the bot`, which keeps the token question and its scenario
`Invalid bot token is asked again` unchanged, and `The installer pairs the owner`.

## ADDED Requirements

### Requirement: The installer finds the bot
Without a bot token the installer SHALL ask for one and check it with Telegram.

#### Scenario: Invalid bot token is asked again
- **WHEN** a token that Telegram refuses is entered, and then a valid one
- **THEN** the installer prints `Telegram refused this token.` and asks again, and `.env` holds the valid token

### Requirement: The installer pairs the owner
After it has written `.env` and before the engine's sign-in, the installer SHALL run `duq pair --status` in the core's
container as it runs `duq login --status`, and nothing more when an owner exists. Otherwise it SHALL run `duq pair`
there on its terminal, or, when the previous `.env` holds `DUQ_TELEGRAM_OWNER_ID` other than empty and `0`,
`duq pair --external-id <that value>`. Any other status, or a failed pairing, SHALL fail the installer. `.env` SHALL
NOT hold `DUQ_TELEGRAM_OWNER_ID`.

#### Scenario: Install pairs the owner by the link
- **GIVEN** an empty install directory, and a bot `duq_bot`
- **WHEN** the token and the engine are entered, and the user `Ann` opens the printed link and presses Start
- **THEN** the installer has printed `Open https://t.me/duq_bot?start=<code> and press Start.` and `Owner: Ann`, and
  goes on to the engine's sign-in
- **AND** `.env` holds the token and no `DUQ_TELEGRAM_OWNER_ID`
- **AND** the core, once started, greets Ann and answers nothing to that Start

#### Scenario: Paired owner is not paired again
- **GIVEN** an installation with an owner
- **WHEN** the install command runs
- **THEN** it prints nothing about the owner and has not run `duq pair` without `--status`

#### Scenario: Install upgrades an owner identifier to the paired owner
- **GIVEN** the production installation whose `.env` holds `DUQ_TELEGRAM_OWNER_ID` of the owner, and a database without
  an owner
- **WHEN** the pipeline deploys this change with `deploy/deploy.sh`, without a terminal
- **THEN** the deployment succeeds, the installer has printed `Owner: <that identifier>`, and `.env` no longer holds
  `DUQ_TELEGRAM_OWNER_ID`
- **AND** the owner receives no second greeting, and the owner's next message `hello` is answered

#### Scenario: Pipeline: An owner identifier of the old configuration chooses the pairing without a dialogue
- **WHEN** the installer chooses the pairing command for an old `.env` with `DUQ_TELEGRAM_OWNER_ID=42`, with
  `DUQ_TELEGRAM_OWNER_ID=0`, and without the variable
- **THEN** it chooses `duq pair --external-id 42`, `duq pair`, and `duq pair`

## MODIFIED Requirements

### Requirement: The installer writes the configuration

`duq install` SHALL write `compose.yaml` and `.env` into the install directory. `.env` holds exactly the variables of
`.env.example`, in its order. The value of a variable is, in this order of preference: its value in an existing
`.env`; its value in the environment of the installer; what the installer finds out; its value in `.env.example`.

#### Scenario: Existing configuration is kept
- **GIVEN** an install directory whose `.env` holds every variable, and one variable that `.env.example` does not have
- **WHEN** `duq install` runs with an empty standard input
- **THEN** it asks nothing and exits with 0
- **AND** `.env` holds the same values and no longer holds the extra variable

#### Scenario: Values of the environment are not asked
- **GIVEN** an empty install directory and the bot token, the engine and the runtime path in the environment
- **WHEN** `duq install` runs with an empty standard input
- **THEN** it asks nothing, and `.env` holds those values

#### Scenario: Database password is generated
- **GIVEN** an empty install directory
- **WHEN** `duq install` has run twice, each in its own directory
- **THEN** each `.env` holds a `DUQ_POSTGRES_PASSWORD` of 32 hexadecimal digits, and the two differ

#### Scenario: Configuration is readable by root only
- **WHEN** `duq install` has written `.env`
- **THEN** the file's permissions are `0600`

### Requirement: Duq greets its owner at its first start

Without an owner in the database the core SHALL NOT start. It SHALL send
`Duq is installed and ready. Write to me here.` to the owner's account in every channel through which it has not done
so, and SHALL record each delivery as an event `owner.greeted` with the data `{"channel": "<name>"}`, only after the
channel accepted it. An unsent greeting SHALL stop the start with `duq: greet the owner through <channel>: <error>`.

#### Scenario: Duq greets its owner at the first start
- **GIVEN** a database with an owner and an empty journal
- **WHEN** the core starts
- **THEN** the owner receives `Duq is installed and ready. Write to me here.`
- **AND** the journal holds one `owner.greeted` with the data `{"channel": "telegram"}`

#### Scenario: Duq greets its owner once
- **GIVEN** a core that has greeted its owner
- **WHEN** the core is restarted
- **THEN** the owner receives nothing

#### Scenario: Undelivered greeting stops the start
- **GIVEN** a database with an owner, an empty journal and a channel whose sends fail
- **WHEN** the core starts
- **THEN** the start fails with the error of the send, and the journal holds nothing

#### Scenario: Undelivered greeting is sent at the next start
- **GIVEN** a database with an owner, an empty journal and a Telegram that fails the next send
- **WHEN** the core starts, and its container is then restarted
- **THEN** the first start ends with `duq: greet the owner through telegram: <error>`, and the owner receives the
  greeting once, after the restart

#### Scenario: Pipeline: Core without an owner does not start
- **GIVEN** a database without an owner
- **WHEN** the core starts
- **THEN** the start fails with `no owner is paired; run the install command on the server`, and the journal holds
  nothing

### Requirement: The install command switches the engine
When the environment of the installer names an engine other than the one of the existing `.env`, the installer SHALL
write that engine and SHALL take the provider's address and the runtime anew from its adapter. Every other
value SHALL be kept.

#### Scenario: Install switches an installation to another engine
- **GIVEN** an install directory whose `.env` holds the engine `antigravity` with its runtime
- **WHEN** `duq install` runs with `DUQ_ENGINE=native` in its environment
- **THEN** `.env` holds `DUQ_ENGINE=native`, `DUQ_ENGINE_URL=https://api.deepseek.com` and
  `DUQ_ENGINE_RUNTIME=/dev/null`
- **AND** the bot token and the database password are the ones it held

#### Scenario: Same engine in the environment changes nothing
- **GIVEN** an install directory whose `.env` holds the engine `antigravity` and the runtime path `/opt/agy`, an
  executable file
- **WHEN** `duq install` runs with `DUQ_ENGINE=antigravity` in its environment
- **THEN** `.env` holds `DUQ_ENGINE_RUNTIME=/opt/agy`

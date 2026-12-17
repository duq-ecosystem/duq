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
- **GIVEN** an empty install directory and the default channel, its credential, the engine and the runtime path in the
  environment
- **WHEN** `duq install` runs with an empty standard input
- **THEN** it asks nothing, and `.env` holds those values

#### Scenario: Database password is generated
- **GIVEN** an empty install directory
- **WHEN** `duq install` has run twice, each in its own directory
- **THEN** each `.env` holds a `DUQ_POSTGRES_PASSWORD` of 32 hexadecimal digits, and the two differ

#### Scenario: Configuration is readable by root only
- **WHEN** `duq install` has written `.env`
- **THEN** the file's permissions are `0600`

### Requirement: The installer finds the bot
Without the credential of the chosen channel the installer SHALL ask for it with the question of the channel's
adapter and check it with the adapter's check; for `telegram` that is the bot token, checked with Telegram.

#### Scenario: Invalid bot token is asked again
- **WHEN** `telegram` is chosen, a token that Telegram refuses is entered, and then a valid one
- **THEN** the installer prints `Telegram refused this token.` and asks again, and `.env` holds the valid token

### Requirement: The installer pairs the owner
After it has written `.env`, the installer SHALL run `duq pair --status` in the core's container, and nothing more when
an owner exists. Otherwise it SHALL run `duq pair` there on its terminal, or `duq pair --external-id <value>` when the
previous `.env` holds the default channel's old owner variable (`DUQ_TELEGRAM_OWNER_ID` for `telegram`) with a value
other than empty and `0`. Any other status, or a failed pairing, SHALL fail the installer. `.env` SHALL NOT hold that
variable.

#### Scenario: Install pairs the owner by the link
- **GIVEN** an empty install directory, and a bot `duq_bot`
- **WHEN** the token and the engine are entered, and the user `Ann` opens the printed link in Telegram
- **THEN** the installer has printed `Open this link in Telegram: https://t.me/duq_bot?start=<code>` and `Owner: Ann`,
  and goes on to the engine's sign-in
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
- **WHEN** the installer chooses the pairing command for an old `.env` whose old owner variable of the default channel
  holds `42`, holds `0`, and is absent
- **THEN** it chooses `duq pair --external-id 42`, `duq pair`, and `duq pair`

### Requirement: An interrupt ends the installer at a question
`duq install` and `duq login` SHALL end with the exit status 130 and the single line `duq: interrupted` on standard
error when they fail after `SIGINT` or `SIGTERM` arrived, whatever the step they were at returned, and `duq install`
SHALL end so when Ctrl-C is pressed in a question or a step of its styled dialogue; the installer SHALL end so while it
waits for an answer.

#### Scenario: Ctrl-C at a question ends the installer
- **GIVEN** the install command waiting at the engine menu
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted`, ends with the exit status 130, and the shell prompt returns

#### Scenario: Pipeline: SIGINT at the first question ends the installer
- **GIVEN** `duq install` waiting at its first question, `Channel [1-<n>]: `, for an input nobody writes to
- **WHEN** it receives `SIGINT`
- **THEN** it exits with 130 and standard error is `duq: interrupted`

### Requirement: On a terminal the installer shows a styled dialogue
When its standard input and its standard output are both terminals, the installer SHALL show, top to bottom: the
wordmark `Duq` in the accent colour and the dim line `Personal AI assistant. Setting up this server.`; the menu
`Channel` (arrow keys and Enter); the chosen channel's credential field; the menu `Engine`; its steps; and
`✓ Duq is installed.` with the channel's dim closing line.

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
- **GIVEN** `duq install` on a terminal, showing the wordmark and, after Enter on the channel menu, the credential field
  of the first channel
- **WHEN** Ctrl-C is pressed
- **THEN** it exits with 130, standard error ends with `duq: interrupted`, and the terminal is restored

### Requirement: Without a terminal the installer prints plain lines
When its standard input or its standard output is not a terminal, the installer SHALL print the questions as lines
(`<n>) <channel>`, `Channel [1-<n>]: `, the channel's credential prompt, `<n>) <engine>`, `Engine [1-<n>]: `), the
line of the channel's check for a refused credential, the output of every command it runs as that command prints it, and the closing line
`Duq is installed.`, and nothing else of its own.

#### Scenario: Pipeline: Plain questions are lines
- **GIVEN** the installer without a terminal
- **WHEN** it asks for the token, which is refused once, and for the engine, answered with `7` and then `2`
- **THEN** it has printed `Telegram bot token (create a bot with @BotFather): `, `Telegram refused this token.`, the
  token question again, `1) antigravity`, `2) claude`, `3) native`, `Engine [1-3]: ` twice, and the answers are the
  accepted token and `claude`

#### Scenario: Pipeline: Plain steps print nothing of their own
- **GIVEN** the installer without a terminal
- **WHEN** a step whose command prints `noise` runs, and the installer closes
- **THEN** the output is `noise` followed by `Duq is installed.`

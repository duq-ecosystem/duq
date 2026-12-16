## ADDED Requirements

### Requirement: On a terminal the installer shows a styled dialogue
When its standard input and its standard output are both terminals, the installer SHALL show, top to bottom: the
wordmark `Duq` in the accent colour and the dim line `Personal AI assistant. Setting up this server.`; the token
field; the question `Engine` as a menu chosen with the arrow keys and Enter; its steps; and `✓ Duq is installed.`
with the dim line `It has written to you in Telegram.`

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
- **GIVEN** `duq install` on a terminal, showing the wordmark and the token field
- **WHEN** Ctrl-C is pressed
- **THEN** it exits with 130, standard error ends with `duq: interrupted`, and the terminal is restored

### Requirement: The styled token question is a field
On a terminal the question `Telegram bot token` SHALL be an input field with the description
`Create a bot with @BotFather and paste its token.`, whose input is visible; a token Telegram refuses SHALL show
`Telegram refused this token.` under the field, which stays for the next answer.

#### Scenario: Pipeline: A refused token is shown under the field
- **GIVEN** the styled token field on a terminal
- **WHEN** an answer whose check is refused is entered, and then one that is accepted
- **THEN** the screen shows `Telegram refused this token.` under the field, and the answer is the accepted one

### Requirement: A styled step shows a duck, then its outcome
On a terminal each step SHALL show an animated duck with the step's title while it runs, then `✓ <title>` when it
succeeds, or `✗ <title>` followed by the step's output when it fails; its output SHALL be shown only then. The steps
SHALL be `Engine runtime` (the runtime's installer, only when it runs), `Database and bus`, `Starting Duq` and `Node`.

#### Scenario: Pipeline: A failing step shows its output
- **GIVEN** a step on a terminal whose command prints `boom` and fails
- **WHEN** the step runs
- **THEN** the screen shows `✗ <title>` followed by `boom`, and the step returns the command's error

#### Scenario: Pipeline: A step shows the duck while it runs and a check mark after
- **GIVEN** a step on a terminal whose command prints `noise` and succeeds
- **WHEN** the step runs
- **THEN** the screen shows the duck and the title while it runs, then `✓ <title>`, and never `noise`

### Requirement: A dialogue in the container has the installer's terminal
The pairing and the engine's sign-in SHALL pass through on the terminal without progress lines of Docker Compose, in
a terminal of the kind of the installer's (`TERM`). A pairing or a sign-in that ends with the exit status 130 SHALL
end the installer as an interruption.

#### Scenario: Ctrl-C in the pairing ends the installer
- **GIVEN** the install command on a terminal, waiting with `Waiting for you in Telegram`
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted`, ends with the status 130, and no owner is stored

### Requirement: The styled dialogue follows the terminal's colours
The colours SHALL be the ANSI 256 colours 214 (accent), 42 (`✓`), 196 (`✗`) and 245 (dim), and SHALL be dropped
where `NO_COLOR` is set or the terminal is dumb. Where the terminal shows no colours, the duck SHALL be replaced by a
braille spinner.

#### Scenario: Pipeline: A step without colours shows a braille spinner
- **GIVEN** a step on a terminal with `NO_COLOR` set
- **WHEN** the step runs
- **THEN** the screen shows a braille spinner and no duck

### Requirement: Without a terminal the installer prints plain lines
When its standard input or its standard output is not a terminal, the installer SHALL print the questions as lines
(`Telegram bot token (create a bot with @BotFather): `, `<n>) <engine>` and `Engine [1-<n>]: `), `Telegram refused this
token.` for a refused token, the output of every command it runs as that command prints it, and the closing line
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

## MODIFIED Requirements

### Requirement: The installer offers the engines

Without an engine name the installer SHALL offer every engine adapter by its name and the adapter's one-line
description: on a terminal as a menu, otherwise as a list by number with a question for a number. The provider's
address SHALL be the one the chosen adapter names. `.env` SHALL hold no model.

#### Scenario: Install offers the engine adapters
- **WHEN** the installer needs the engine without a terminal and `1` is entered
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

#### Scenario: The engine menu describes every engine
- **WHEN** the installer needs the engine on a terminal
- **THEN** the menu shows `antigravity — Google Antigravity CLI, your Google account`,
  `claude — Claude Code CLI, your Claude subscription` and
  `native — any OpenAI-compatible provider, an API key`

### Requirement: The installer pairs the owner
After it has written `.env` and before the engine's sign-in, the installer SHALL run `duq pair --status` in the core's
container as it runs `duq login --status`, and nothing more when an owner exists. Otherwise it SHALL run `duq pair`
there on its terminal, or, when the previous `.env` holds `DUQ_TELEGRAM_OWNER_ID` other than empty and `0`,
`duq pair --external-id <that value>`. Any other status, or a failed pairing, SHALL fail the installer. `.env` SHALL
NOT hold `DUQ_TELEGRAM_OWNER_ID`.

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
- **WHEN** the installer chooses the pairing command for an old `.env` with `DUQ_TELEGRAM_OWNER_ID=42`, with
  `DUQ_TELEGRAM_OWNER_ID=0`, and without the variable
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
- **GIVEN** `duq install` waiting at `Telegram bot token (create a bot with @BotFather):` for an input nobody writes to
- **WHEN** it receives `SIGINT`
- **THEN** it exits with 130 and standard error is `duq: interrupted`

### Requirement: One install command sets Duq up

`README.md` SHALL state one install command. It runs `install.sh`, which SHALL refuse to run without root rights or
without Docker, and otherwise SHALL leave Duq installed in the install directory and running: the stack healthy, the
node connected, the owner greeted. On success `install.sh` SHALL print nothing of its own: the image is pulled with
`docker pull --quiet`, and the output is that of `duq install`.

#### Scenario: Install script installs Duq on the production server
- **WHEN** the install command of `README.md` is run as root on the production server
- **THEN** the stack is healthy, the owner has received the greeting in Telegram, and a message `hello` of the owner
  is answered
- **AND** `GET /nodes/server` answers with the revision of the installed image
- **AND** a second run of the install command exits with 0 and leaves `.env` unchanged

#### Scenario: Install script refuses a user other than root
- **WHEN** `install.sh` is run by a user other than root
- **THEN** it exits with a non-zero status and prints `install: run as root`

#### Scenario: Install script refuses a machine without Docker
- **WHEN** `install.sh` is run where no `docker` program is found
- **THEN** it exits with a non-zero status and prints `install: Docker with the Compose plugin is required`

#### Scenario: Install script and example configuration name one image
- **WHEN** the default image of `install.sh` is compared with `DUQ_IMAGE` of `.env.example`
- **THEN** they are equal

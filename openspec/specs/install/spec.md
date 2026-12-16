# install Specification

## Purpose

One command sets Duq up on the machine it will run on, and upgrades it there. The installer asks only for what it
cannot find, signs the engine in on its own terminal and starts everything; Duq then writes to its owner first. This
spec states what that command does and what the owner sees.

## Requirements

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

### Requirement: The installer signs the engine in

Before it starts the core the installer SHALL start the database and ask the engine whether it is signed in and, when
it is not, SHALL run the engine's sign-in on its own terminal. `duq login --status` SHALL exit with 0 when the runtime
is signed in and with 1 when it is not.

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

### Requirement: The installer starts Duq

The installer SHALL start the stack and wait until it is healthy, then SHALL put the node program into the install
directory and install the node, and SHALL print `Duq is installed.` A step that fails SHALL end the installer with a
non-zero status and the output of the failed step.

#### Scenario: Install starts the stack and the node
- **WHEN** `duq install` runs
- **THEN** it has run, in this order: the stack start that waits for health, the copy of the node program out of the core's container, the node's installation with the `.env` of the install directory
- **AND** it exits with 0 after printing the closing line `Duq is installed.`

#### Scenario: Failed stack start fails the install
- **GIVEN** a stack that does not start
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status, and has neither installed the node nor printed the closing line

#### Scenario: Extra argument after install
- **WHEN** `duq install extra` runs
- **THEN** it exits with a non-zero status and prints `duq: unexpected argument: extra`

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

### Requirement: A signed-out engine says so

A step on an engine whose runtime is not signed in SHALL fail with the error of the engine port for a signed-out
engine, and after the runtime is signed in the next step SHALL answer without a new engine. The owner of a turn that
failed so SHALL receive `Turn failed: the engine is signed out; run the install command on the server again.`

#### Scenario: Signed-out engine refuses the step
- **GIVEN** an engine whose runtime is signed out
- **WHEN** a step is made
- **THEN** it fails with the signed-out error

#### Scenario: Engine signed in between steps answers
- **GIVEN** an engine whose step failed with the signed-out error
- **WHEN** the runtime is signed in and a step with the message `ping` is made on the same engine
- **THEN** the step is answered

#### Scenario: Signed-out engine tells the owner how to sign in
- **GIVEN** a core whose engine is signed out
- **WHEN** the owner sends `hello`
- **THEN** the owner receives `Turn failed: the engine is signed out; run the install command on the server again.`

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

### Requirement: One install command sets Duq up

`README.md` SHALL state one install command. It runs `scripts/install.sh` of the repository, fetched from
`https://raw.githubusercontent.com/duq-ecosystem/duq/master/scripts/install.sh`, which SHALL refuse to run without
root rights or without Docker, and otherwise SHALL leave Duq installed in the install directory and running: the stack
healthy, the node connected, the owner greeted.

#### Scenario: Install script installs Duq on the production server
- **WHEN** the install command of `README.md` is run as root on the production server
- **THEN** the stack is healthy, the owner has received the greeting in Telegram, and a message `hello` of the owner
  is answered
- **AND** `GET /nodes/server` answers with the revision of the installed image
- **AND** a second run of the install command exits with 0 and leaves `.env` unchanged

#### Scenario: Install script refuses a user other than root
- **WHEN** `scripts/install.sh` is run by a user other than root
- **THEN** it exits with a non-zero status and prints `install: run as root`

#### Scenario: Install script refuses a machine without Docker
- **WHEN** `scripts/install.sh` is run where no `docker` program is found
- **THEN** it exits with a non-zero status and prints `install: Docker with the Compose plugin is required`

#### Scenario: Install script and example configuration name one image
- **WHEN** the default image of `scripts/install.sh` is compared with `DUQ_IMAGE` of `deploy/.env.example`
- **THEN** they are equal

### Requirement: Login status tells an error from a signed-out runtime

`duq login --status` SHALL exit with 2 and one line `duq: <error>` on standard error when it cannot tell whether the
runtime is signed in. The installer SHALL run the sign-in only when the status is 1; any other non-zero status SHALL
end the installer with a non-zero status, after the output of `duq login --status`.

#### Scenario: Login status reports an error
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** `duq login --status` runs
- **THEN** it exits with 2 and standard error is `duq: DUQ_ENGINE: no engine adapter named "nothing"`

#### Scenario: Failed login status fails the install
- **GIVEN** a `duq login --status` that exits with 2
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status after the line `duq: <error>` of the status, and has neither run the
  sign-in nor started the stack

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

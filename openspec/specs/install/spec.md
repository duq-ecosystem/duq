# install Specification

## Purpose

One command sets Duq up on the machine it will run on, and upgrades it there. The installer asks only for what it
cannot find, signs the engine in on its own terminal and starts everything; Duq then writes to its owner first. This
spec states what that command does and what the owner sees.

## Requirements

### Requirement: The installer writes the configuration

`duq install` SHALL write `compose.yaml` and `.env` into the install directory. `.env` holds exactly the variables of
`.env.example`, in its order. A value is, in this order: for `DUQ_IMAGE` and `DUQ_ENGINE`, the installer's
environment; the existing `.env`; the environment; what the installer finds out; `.env.example`. `COMPOSE_PROFILES` is
computed on every run. `DUQ_STORE_KEY` and `DUQ_POSTGRES_PASSWORD` are generated once.
`.env` SHALL hold no credential of a channel.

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

#### Scenario: Pipeline: The image of the environment replaces the image of the installation
- **GIVEN** an install directory whose `.env` holds `DUQ_IMAGE=registry.example/duq:1` and a `DUQ_HTTP_PORT`
- **WHEN** the configuration is written with `DUQ_IMAGE=registry.example/duq:2` and another `DUQ_HTTP_PORT` in the
  installer's environment
- **THEN** `.env` holds `DUQ_IMAGE=registry.example/duq:2` and the `DUQ_HTTP_PORT` it held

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

Before it starts the core the installer SHALL start the database and, when the status of the sign-in of its step
`Database` is no, SHALL run the engine's sign-in on its own terminal: `duq login` in the container of the service
`engine` for an engine with a runtime, and in the core's container otherwise. `duq login --status` SHALL exit with 0
when the sign-in is kept and with 3 when it is not. `COMPOSE_PROFILES` SHALL name `runtime` for an engine with a
runtime, and for no other.

#### Scenario: Install signs a signed-out engine in
- **GIVEN** a signed-out runtime
- **WHEN** `duq install` runs
- **THEN** it has run the sign-in in the container that runs the engine, with the database started, before it started the core

#### Scenario: Signed-in engine is not signed in again
- **GIVEN** a signed-in runtime
- **WHEN** `duq install` runs
- **THEN** it has not run the sign-in

#### Scenario: Failed sign-in fails the install
- **GIVEN** a sign-in that exits with a non-zero status
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status and has not started the stack

#### Scenario: Login status of a signed-in runtime
- **GIVEN** an engine whose sign-in is kept
- **WHEN** `duq login --status` runs
- **THEN** it exits with 0

#### Scenario: Login status of a signed-out runtime
- **GIVEN** an engine whose adapter keeps its sign-in, with none kept
- **WHEN** `duq login --status` runs
- **THEN** it exits with 3 and prints nothing to standard error

#### Scenario: Pipeline: The installer chooses the service and the profile by the engine
- **WHEN** the installer runs on a stack in memory for an engine adapter with a runtime and for one without
- **THEN** for the adapter with a runtime it has asked the status of the sign-in in the service `engine` and written
  a `COMPOSE_PROFILES` that names `runtime`, and for the other it has asked it in the service `duq` and written a
  `COMPOSE_PROFILES` that does not

### Requirement: The installer starts Duq

The installer SHALL give the core the node's key, start the stack and wait until it is healthy, then SHALL put the
node program into the install directory and install the node, and SHALL print `Duq is installed.` It SHALL generate
`DUQ_NODE_KEY` when no existing `.env` holds it, and SHALL keep an existing one. A step that fails SHALL end the
installer with a non-zero status and the output of the failed step.

#### Scenario: Install starts the stack and the node
- **WHEN** `duq install` runs
- **THEN** it has run, in this order: `duq node --name <DUQ_NODE_NAME>` in the core's container with the
  key of `.env` on standard input, the stack start that waits for health, the copy of the node program out of the
  core's container, the node's installation with the `.env` of the install directory
- **AND** it exits with 0 after printing the closing line `Duq is installed.`

#### Scenario: Pipeline: The node's key is generated once
- **GIVEN** an empty install directory
- **WHEN** `duq install` has written `.env`, and then runs again there
- **THEN** `.env` holds a `DUQ_NODE_KEY` of 64 hexadecimal digits, the same after the second run

#### Scenario: Failed stack start fails the install
- **GIVEN** a stack that does not start
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status, and has neither installed the node nor printed the closing line

#### Scenario: Extra argument after install
- **WHEN** `duq install extra` runs
- **THEN** it exits with a non-zero status and prints `duq: unexpected argument: extra`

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

### Requirement: Login status tells an error from a signed-out runtime

`duq login --status` SHALL exit with 2 and one line `duq: <error>` on standard error when it cannot tell whether the
runtime is signed in. The installer SHALL run the sign-in only when the status is 1; any other non-zero status SHALL
end the installer with a non-zero status, after the output of `duq login --status`.

#### Scenario: Login status reports an error
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** `duq login --status` runs
- **THEN** it exits with 2 and standard error is
  `duq: DUQ_ENGINE: unknown engine "nothing": one of antigravity, claude, native`

#### Scenario: Failed login status fails the install
- **GIVEN** a `duq login --status` that exits with 2
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status after the line `duq: <error>` of the status, and has neither run the
  sign-in nor started the stack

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
- **THEN** the terminal shows the wordmark `Duq`, `✓ Database`, `✓ Starting Duq`, `✓ Node` and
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

### Requirement: The styled token question is a field

On a terminal the question `Telegram bot token` SHALL be an input field with the description
`Create a bot with @BotFather and paste its token.`, whose input is visible; a token Telegram refuses SHALL show
`Telegram refused this token.` under the field, which stays for the next answer; an accepted token SHALL leave
`✓ Telegram bot token` in place of the field (`Every question of a terminal is one drawing`).

#### Scenario: Pipeline: A refused token is shown under the field
- **GIVEN** the styled token field on a terminal
- **WHEN** an answer whose check is refused is entered, and then one that is accepted
- **THEN** the screen shows `Telegram refused this token.` under the field, and the answer is the accepted one

### Requirement: A styled step shows a duck, then its outcome
On a terminal each step SHALL show an animated duck with the step's title while it runs, then `✓ <title>` when it
succeeds, or `✗ <title>` followed by the step's output when it fails; its output SHALL be shown only then. The steps
SHALL be `Engine runtime` (the runtime's installer, only when it runs), `Database`, `Starting Duq` and `Node`.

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
end the installer as an interruption: with the exit status 130 and no line of the installer's own, so that the line
`duq: interrupted` the command in the container printed is the only one, on a line of its own.

#### Scenario: Ctrl-C in the pairing ends the installer
- **GIVEN** the install command on a terminal, waiting with `Waiting for you in Telegram`
- **WHEN** the owner presses Ctrl-C
- **THEN** the terminal shows `duq: interrupted` once, on a line of its own, the command ends with the status 130,
  and no owner is stored

#### Scenario: Pipeline: Ctrl-C at the key question of the installer shows one line
- **GIVEN** `duq install` on a terminal with the engine `native` without a key, at `API key of the model provider:`
- **WHEN** Ctrl-C is pressed
- **THEN** it exits with 130, and the terminal shows `duq: interrupted` once, on a line of its own

### Requirement: The styled dialogue follows the terminal's colours
The colours SHALL be the ANSI 256 colours 214 (accent), 42 (`✓`), 196 (`✗`) and 245 (dim), and SHALL be dropped
where `NO_COLOR` is set or the terminal is dumb. Where the terminal shows no colours, the duck SHALL be replaced by a
braille spinner.

#### Scenario: Pipeline: A step without colours shows a braille spinner
- **GIVEN** a step on a terminal with `NO_COLOR` set
- **WHEN** the step runs
- **THEN** the screen shows a braille spinner and no duck

### Requirement: Without a terminal the installer prints plain lines

Without a terminal on its input or its output the installer SHALL print each choice as the lines `<n>) <option>` and
`<question> [1-<n>]: `, the prompt of the channel's credential, the output of every command it runs and
`Duq is installed.`, and nothing else of its own. A refused answer SHALL print its refusal as a line and the prompt
again, and an accepted one nothing; an answer that names no option is refused with
`Answer with a number from 1 to <n>.`.

#### Scenario: Pipeline: Plain questions are lines
- **GIVEN** the installer without a terminal
- **WHEN** it asks for the token, which is refused once, and for the engine, answered with `7` and then `2`
- **THEN** it has printed `Telegram bot token (create a bot with @BotFather): `, `Telegram refused this token.`, the
  token question again, `1) antigravity`, `2) claude`, `3) native`, `Engine [1-3]: `,
  `Answer with a number from 1 to 3.` and `Engine [1-3]: ` again, and the answers are the accepted token and
  `claude`

#### Scenario: Pipeline: Plain steps print nothing of their own
- **GIVEN** the installer without a terminal
- **WHEN** a step whose command prints `noise` runs, and the installer closes
- **THEN** the output is `noise` followed by `Duq is installed.`

### Requirement: The core does not start without an owner
Without an owner in the database the core SHALL NOT start, and its first start SHALL append no `owner.greeted`.

#### Scenario: Pipeline: Core without an owner does not start
- **GIVEN** a database without an owner
- **WHEN** the core starts
- **THEN** the start fails with `no owner is paired; run the install command on the server`, and the journal holds
  nothing

#### Scenario: Pipeline: The first start greets with the version
- **GIVEN** a database with an owner, an empty journal, and an engine signed in
- **WHEN** the core starts
- **THEN** the journal holds the input of its version, and the journal holds no `owner.greeted`

### Requirement: A line with the duck sends the terminal no query
A step of the installer, the wait of the pairing and the check of a sign-in's answer on a terminal (the lines with the
duck, which have no input field) SHALL send the terminal no query, at their start or at their end, and SHALL NOT read
it, so that no reply of the terminal is left for its next reader, however long the round trip of the link.

#### Scenario: A second install shows the sign-in screen without a stray reply
- **GIVEN** the production installation with the engine `claude` signed out, and a terminal over `ssh -t` whose round
  trip exceeds 500 ms
- **WHEN** the install command of `README.md` runs again over the existing configuration
- **THEN** the Claude CLI's sign-in screen shows no terminal reply such as `^[[?61;1;21;22c`, neither before it nor in
  its input line

#### Scenario: Pipeline: A line with the duck sends the terminal no query
- **GIVEN** a step, the wait of the pairing and the check of a sign-in's answer, each on a terminal
- **WHEN** each runs and ends
- **THEN** nothing it drew holds `ESC [ ? 2026 $ p`, `ESC [ ? 2027 $ p`, `ESC [ ? u` or `ESC [ c`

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

### Requirement: One install command sets Duq up, verified on the stack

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

### Requirement: The installer gives the channel's credential to the store of secrets

The installer SHALL ask nothing when the status of the credential of its step `Database` is yes. Otherwise it SHALL
take the credential from the variable the channel's adapter names in the installer's environment, or ask with the
adapter's question until the adapter's check accepts the answer, and SHALL give it to `duq credential` in the core's
container on standard input and in no argument.

#### Scenario: A token Telegram refuses is asked for again
- **WHEN** the install command runs on a clean machine, `telegram` is chosen, a token that Telegram refuses is
  entered, and then a valid one
- **THEN** the installer shows `Telegram refused this token.` and asks again
- **AND** the store of secrets keeps the valid token under `channel/telegram`, and `.env` holds no token

#### Scenario: Pipeline: A credential the store keeps and the platform accepts is not asked for
- **GIVEN** a stack in memory whose status of `credential` is yes
- **WHEN** the installer runs with an empty standard input
- **THEN** it asks nothing about the credential and gives the core none

#### Scenario: Pipeline: A kept credential the platform refuses is asked again on a terminal
- **GIVEN** a stack in memory whose status of `credential` is no, and an installer with a terminal
- **WHEN** the installer is answered with a credential its check accepts
- **THEN** the stack was asked `credential --accepted`, the question was asked once, and the stack was given the
  answer on the standard input of `duq credential`

#### Scenario: Pipeline: The credential reaches the core on standard input only
- **GIVEN** a stack in memory whose status of `credential` is no
- **WHEN** the installer is answered with a credential its check accepts
- **THEN** the stack was given the credential on the standard input of `duq credential`, and no argument of any
  command it was given holds the credential

### Requirement: The installer pairs the owner once

In the step `Database` the installer SHALL run `duq pair --status` in the core's container. When an owner is paired
it SHALL run no pairing. Otherwise, after the credential and the node's key are given to the core, it SHALL run
`duq pair` there on its terminal. A status other than 0 and 1, or a failed pairing, SHALL fail the installer. The
installer SHALL read and write no variable that names a person.

#### Scenario: The installer pairs the owner by the link of the channel
- **GIVEN** an empty install directory, and a bot `duq_bot`
- **WHEN** the token and the engine are entered, and the user `Ann` opens the printed link in Telegram
- **THEN** the installer has printed `Open this link in Telegram: https://t.me/duq_bot?start=<code>` and `Owner: Ann`,
  and goes on to the engine's sign-in
- **AND** the core, once started, greets Ann and answers nothing to that Start

#### Scenario: An installation with an owner is not paired again
- **GIVEN** an installation with an owner
- **WHEN** the install command runs
- **THEN** it prints nothing about the owner and has not run `duq pair` without `--status`

#### Scenario: Pipeline: A pairing status that is an error stops the installer
- **GIVEN** a stack in memory whose `duq pair --status` fails with a status other than 0 and 1
- **WHEN** the installer runs
- **THEN** it fails with that error, and has run neither the pairing nor the start of the stack

### Requirement: The styled dialogue has left the terminal when it returns

When a question or a step of the styled dialogue returns, nothing the dialogue started SHALL still read or write
the terminal, so the caller may close the terminal as soon as it returns.

#### Scenario: Pipeline: The engine menu interrupted by Ctrl-C has left the terminal
- **GIVEN** the styled engine menu on a terminal
- **WHEN** Ctrl-C is pressed and the terminal is closed as soon as the question returns
- **THEN** the question returns the interruption, and the race detector, under which the pipeline runs every test,
  reports no data race

### Requirement: An engine without a runtime leaves no service of a runtime

When the chosen engine has no runtime, the installer and `duq switch` SHALL remove the container of the service
`engine` before they start the stack, so that no container of it exists after the run. For an engine with a runtime
they SHALL remove nothing.

#### Scenario: A switch back to an engine without a runtime leaves no container of the runtime's service
- **GIVEN** the production installation with the engine `claude`, whose runtime's service runs
- **WHEN** the install command of `README.md` is run with `DUQ_ENGINE=native`
- **THEN** no container of the service `engine` exists, and the owner's next message is answered

#### Scenario: Pipeline: The runtime's service is removed before the stack starts
- **WHEN** the installer starts a stack in memory for an engine adapter without a runtime, and for one with a runtime
- **THEN** for the adapter without a runtime the stack was asked to remove the service `engine` and then to start,
  in this order, and for the adapter with a runtime it was asked to start only

### Requirement: Ctrl-C at a line with the duck is the SIGINT of the terminal

Ctrl-C at a line with the duck SHALL be the SIGINT of the terminal, which stops the line's command and ends the
command that shows the line as an interrupt does: `duq install` with the exit status 130 and `duq: interrupted` once,
on a line of its own.

#### Scenario: Ctrl-C at the step Database ends the installer
- **GIVEN** the install command on a terminal, at the step `Database`
- **WHEN** the owner presses Ctrl-C
- **THEN** the terminal shows `duq: interrupted` once, on a line of its own, and the command ends with the status 130

#### Scenario: Pipeline: An interrupted step returns only after its command stopped
- **GIVEN** a step on a terminal whose command runs until it is stopped
- **WHEN** the installer's context is cancelled, as the SIGINT of Ctrl-C does
- **THEN** the step returns the cancellation, and only after its command stopped

#### Scenario: Pipeline: Ctrl-C at the step Database on a controlling terminal ends the installer
- **GIVEN** `duq install` on its controlling terminal, over an installation whose owner is known, at the step
  `Database`
- **WHEN** Ctrl-C is pressed
- **THEN** it exits with 130, and the terminal shows `duq: interrupted` once, on a line of its own

### Requirement: install is built of these packages

The capability SHALL be built of: `internal/install`, the use cases; `internal/install/screen`, the terminal, and
`screentest`, the emulated terminal its tests and `test/compose` read; `internal/install/compose`, what the
installer does outside its process; `internal/provision`, what `duq credential`, `duq node` and `duq login` do;
`deploy`, the two embedded files; and `scripts/install.sh`. `cmd/duq` wires them.

#### Scenario: Pipeline: The linter holds the imports of the packages of install
- **WHEN** the linter runs over the repository
- **THEN** each package named here has one strict rule of its own that allows exactly the imports its requirement
  below names, and the run is green

### Requirement: The package internal/install

`internal/install` SHALL import the standard library without `os/exec`, `net` and `net/http`, and `deploy`,
`internal/atomicfile`, `internal/engine/adapter`, `internal/channel/adapter`,
`internal/nodes` and `internal/secrets`. It SHALL reach the terminal, Docker and the core only through its ports,
and SHALL read no environment but the lookup it is given. Its importers are `cmd/duq`, `internal/install/screen`
and `internal/install/compose`.

#### Scenario: Pipeline: The installer may start no program and open no connection
- **WHEN** a file of `internal/install` imports `os/exec`, `net/http`, an adapter registry, `internal/install/screen`
  or `internal/install/compose`
- **THEN** the linter refuses it

### Requirement: The package internal/install/screen

`internal/install/screen` SHALL implement the installer's, the pairing's and the sign-in's screen, styled and
plain, one function each that returns the styled one on a terminal; `Measure` alone asks the kernel for the
terminal, its size and colours. It SHALL import the
standard library, `internal/install`, `charm.land/...`, `github.com/charmbracelet/colorprofile`,
`github.com/boombuler/barcode` and `golang.org/x/term`, be imported only by `cmd/duq`, and take its environment
from its caller.

#### Scenario: Pipeline: The Charm stack stays in the screen
- **WHEN** a file outside `internal/install/screen` imports `charm.land/huh/v2` or `github.com/charmbracelet/colorprofile`
- **THEN** the linter refuses it

### Requirement: The package internal/install/compose

`internal/install/compose` SHALL implement the ports `Stack`, `Machine` and `Core` of the installer: it is the one
place that builds a command line of Docker, of Docker Compose and of a host's program, gives a started program the
environment it is built with and nothing of its own process, and asks the installed core over HTTP. It SHALL import the standard library, `internal/install` and
`internal/atomicfile`, and SHALL be imported only by `cmd/duq`.

#### Scenario: Pipeline: The deployment installs Duq by the commands of compose
- **WHEN** the pipeline deploys a commit of `master` with `duq deploy` on the production installation (`A-13`)
- **THEN** the commit's `duq install` has ended with a healthy stack and an installed node, and `GET /health` and
  `GET /nodes/<DUQ_NODE_NAME>` report the commit, by the commands this package builds

### Requirement: The package deploy and the install script

The package `deploy` SHALL hold `compose.yaml` and `.env.example` embedded as `Compose` and `EnvExample` and the
rule of a line of `.env`, import the standard library only, and be imported only by `internal/install` and tests.
`scripts/install.sh` SHALL be one POSIX `sh` brace group closed by `}` on its last line, which checks root and
Docker, takes `duq` out of the image into a file beside its place, renames it to `<DUQ_DIR>/duq`, and runs
`<DUQ_DIR>/duq install` on the terminal.

#### Scenario: A partly downloaded install script does nothing
- **WHEN** the install command of `README.md` is cut off at any byte before the closing `}` of the script reaches
  `sh`
- **THEN** nothing is pulled, written or started on the machine

#### Scenario: The install command run again replaces the program whole
- **GIVEN** the production installation, whose `duq` is the inode `I`
- **WHEN** the install command of `README.md` is run again
- **THEN** `<DUQ_DIR>/duq` is another inode than `I`, the directory holds no other file than `compose.yaml`, `.env`,
  `duq` and `duq-node`, and the command ends with `Duq is installed.`

### Requirement: The screens of the pairing and of a sign-in

`provision.Screen` (`Ask`, `Check`, `Steps`) and the method set of `screen.ForPairing` (`Pair`) SHALL be declared by
their callers. The screen of a sign-in SHALL be one type over the installer's screen: its `Ask` is that screen's
`Ask` with the accepted line `Signed in`, refusing an empty answer with `The answer is empty.` before the sign-in's
check. `Pair` SHALL show the link, then the line its work returned, and nothing of its own when the work failed on a
plain screen.

#### Scenario: Pipeline: A refused sign-in is shown and tried again
- **GIVEN** the styled sign-in screen and a check that refuses `sk-bad` with `the provider refused this key` and
  accepts `sk-good`
- **WHEN** `sk-bad` and Enter are typed, and then the answer is edited to `sk-good` and Enter is pressed
- **THEN** after the first answer the screen shows the one field with `sk-bad` and the refusal under it, no cross
  and no second field; the check was asked of each answer once; and after the second the screen shows `✓ Signed in`
  and neither the field nor the refusal

#### Scenario: Pipeline: The plain sign-in prints a refusal as a line and asks again
- **GIVEN** the plain sign-in screen whose input holds an empty line, a line of spaces, `bad` and ` key `, and a
  check that accepts `key` alone
- **WHEN** the question is asked
- **THEN** it has printed the prompt and `The answer is empty.` twice, the prompt and the check's refusal, and the
  prompt again; the check was asked of `bad` and of `key`

### Requirement: The port Stack of the installer

`internal/install` SHALL declare `Stack`, the install directory's stack on Docker Compose: `Compose`, `InCore`,
`Status`, `Dialogue`. `Status` SHALL run `duq <command> --<flag>` in a one-off container of the service: true for
exit 0, false for 3, any other end an error naming the command, the exit 1 of Docker included. `Dialogue` SHALL run
`duq <command>` there on the installer's terminal, `ErrDialogueInterrupted` for exit 130. `InCore` SHALL give its
text on standard input.

#### Scenario: Pipeline: A status that is neither yes nor no stops the installer
- **GIVEN** a stack in memory whose `Status` of `login` returns an error
- **WHEN** the installer runs
- **THEN** it fails with that error, and has run neither the sign-in nor the start of the stack

#### Scenario: Pipeline: An interrupted dialogue in the container ends the installer as an interruption
- **GIVEN** a stack in memory whose `Dialogue` of `pair` returns `ErrDialogueInterrupted`
- **WHEN** the installer runs
- **THEN** it returns `ErrDialogueInterrupted`, and has not started the stack

#### Scenario: Pipeline: The exit status of Docker's own failure is not a no
- **WHEN** the end of a status command is read for the exit statuses 0, 3, 1, 2 and 125
- **THEN** it is yes, no, and three errors, each holding its exit status

### Requirement: What install stores

The capability SHALL have no table. An installation is these files of the install directory, each replaced whole
through `internal/atomicfile`: `compose.yaml` and `.env` (mode `0600`) by `duq install`; `duq` (`0755`) by
`install.sh` and `duq deploy`; `duq-node` (`0755`) by `duq install`, from the image `.env` names. `.env` holds three
secrets only: `DUQ_POSTGRES_PASSWORD`, `DUQ_STORE_KEY`, `DUQ_NODE_KEY`. `duq credential` keeps the secret
`channel/<adapter>`.

#### Scenario: An installation is the files of its directory
- **WHEN** the install command of `README.md` has run on the production server
- **THEN** the install directory holds `compose.yaml`, `.env` with the mode `0600`, `duq` and `duq-node`, the table
  `secrets` holds the row `channel/telegram`, and no table of the database belongs to the installer

### Requirement: The variables the installer decides

Of `.env` the installer SHALL decide: `DUQ_POSTGRES_PASSWORD`, `DUQ_STORE_KEY` and `DUQ_NODE_KEY` (32, 64 and 64
generated hexadecimal digits); `DUQ_DEFAULT_CHANNEL` and `DUQ_ENGINE` (an adapter's name; another stops it, naming
the variable); `DUQ_ENGINE_URL`; `DUQ_ENGINE_RUNTIME` (an executable file, or `/dev/null`); `COMPOSE_PROFILES`, `runtime` for an engine with a
runtime and empty otherwise. No variable has a default in code.

#### Scenario: Pipeline: A default channel that is no adapter stops the installer
- **GIVEN** `.env` with `DUQ_DEFAULT_CHANNEL=pigeon`, which no channel adapter is named
- **WHEN** the installer runs
- **THEN** it fails with an error that names `DUQ_DEFAULT_CHANNEL` and `pigeon`, and has started nothing

### Requirement: The libraries of install

The capability SHALL use: `charm.land/huh/v2` (menus and fields), `charm.land/bubbletea/v2` and
`charm.land/bubbles/v2` (the line with the duck), `charm.land/lipgloss/v2` and
`github.com/charmbracelet/colorprofile` (colours), `github.com/boombuler/barcode` (the QR code), `golang.org/x/term`
(the size), `github.com/vito/midterm` (the tests' terminal). By hand: the reader of `.env`, the OSC 8 hyperlink
(lipgloss ends it with BEL), the line with the duck (it has no input).

#### Scenario: Pipeline: The line with the duck is a program without input
- **GIVEN** a step on a terminal
- **WHEN** it runs and ends while keys are typed
- **THEN** the step has read none of them: the next question receives them

### Requirement: The installer pairs the owner in the database
After it has written `.env`, the installer SHALL run `duq pair --status` in the core's container, and nothing more when
an owner exists. Otherwise it SHALL run `duq pair` there on its terminal. Any other status, or a failed pairing, SHALL
fail the installer. Every installation keeps its owner in the database: the installer reads no owner identifier of
an older configuration.

#### Scenario: Install pairs the owner by the link
- **GIVEN** an empty install directory, and a bot `duq_bot`
- **WHEN** the token and the engine are entered, and the user `Ann` opens the printed link in Telegram
- **THEN** the installer has printed `Open this link in Telegram: https://t.me/duq_bot?start=<code>` and `Owner: Ann`,
  and goes on to the engine's sign-in
- **AND** `.env` holds no token
- **AND** the core, once started, greets Ann and answers nothing to that Start

#### Scenario: Paired owner is not paired again
- **GIVEN** an installation with an owner
- **WHEN** the install command runs
- **THEN** it prints nothing about the owner and has not run `duq pair` without `--status`

### Requirement: The installer's input is read by its questions and its dialogues alone

A program that `duq install`, `duq switch` or `duq deploy` starts SHALL be given an empty standard input, but two: a
dialogue in a container (`duq pair`, `duq login`), which is given the installer's own, and a command of `InCore`,
which is given its text. No other command of Docker or Docker Compose, no installer of a runtime, no
`duq-node install` and no `duq install` of a deployment SHALL read what the owner types or pipes to the installer.

#### Scenario: Pipeline: A command of the stack reads nothing of the installer's input
- **GIVEN** a stack on the real Docker Compose whose installer's input holds a Compose file
- **WHEN** the stack is asked for `--file - config`, a command of Docker Compose that reads its Compose file from the
  standard input
- **THEN** the command fails with `empty compose file`

#### Scenario: Pipeline: A deployment whose programs read no input deploys its commit
- **GIVEN** the production installation
- **WHEN** the merge queue pushes the commit `H` of this change to `master`
- **THEN** the step `Deploy` of the job `release` is green, and `GET /health` reports `H`

### Requirement: A new installation does not join a Compose project of the machine

In an install directory without `.env`, `duq install` SHALL read the names of the machine's Compose projects by
`docker compose ls --all --quiet`, in the step `Compose project`, before it asks, writes `.env` or runs anything
in a stack. When `COMPOSE_PROJECT_NAME` of the new installation is one of them, it SHALL end with an error that names
the variable and the project, says that without its `.env` the keys of its installation are lost, and asks for
another name.

#### Scenario: The install command does not enter a project the machine already has
- **GIVEN** the production server, whose installation is the Compose project `P`, and the identifiers of the
  containers of `P`
- **WHEN** the install command of `README.md` is run with `DUQ_DIR` set to an empty directory and
  `COMPOSE_PROJECT_NAME=P`
- **THEN** the terminal shows `✗ Compose project` and
  `duq: COMPOSE_PROJECT_NAME: the Compose project P already exists on this machine, and without its .env the keys
  of its installation are lost; run the install command with COMPOSE_PROJECT_NAME set to another name`, asks nothing, the directory holds no `.env`, and the containers of `P`
  have the identifiers they had

#### Scenario: An upgrade stays in the project of its installation
- **GIVEN** the production installation
- **WHEN** the install command of `README.md` is run again
- **THEN** the terminal shows no line `Compose project` and ends with `Duq is installed.`

#### Scenario: Pipeline: A new installation under a taken project name is refused before a question
- **GIVEN** an empty install directory, and a stack in memory that answers `ls --all --quiet` with the lines
  `other` and `duq`
- **WHEN** the installer runs with nothing of `COMPOSE_PROJECT_NAME` in its environment
- **THEN** it fails with an error that holds `COMPOSE_PROJECT_NAME`, `the Compose project duq already exists` and
  `without its .env the keys of its installation are lost`,
  the screen was asked no question, the directory holds no `.env`, and the stack was asked `ls --all --quiet` and
  nothing else

#### Scenario: Pipeline: A new installation under a free project name is installed
- **GIVEN** an empty install directory, and a stack in memory that answers `ls --all --quiet` with the line `duq`
- **WHEN** the installer runs with `COMPOSE_PROJECT_NAME=duq2` in its environment
- **THEN** it ends without an error and `.env` holds `COMPOSE_PROJECT_NAME=duq2`

#### Scenario: Pipeline: A name that only begins like a project's is free
- **GIVEN** an empty install directory, and a stack in memory that answers `ls --all --quiet` with the line
  `duq-old`
- **WHEN** the installer runs with nothing of `COMPOSE_PROJECT_NAME` in its environment
- **THEN** it ends without an error and `.env` holds `COMPOSE_PROJECT_NAME=duq`

#### Scenario: Pipeline: An installation that holds its configuration does not read the projects
- **GIVEN** an install directory whose `.env` holds every variable, and a stack in memory
- **WHEN** the installer runs
- **THEN** the stack was not asked `ls`, and the installer ends without an error

#### Scenario: Pipeline: The real Compose keeps the containers of the project that was not entered
- **GIVEN** a Compose project `P` started on the real Docker Compose from a directory of the test, with one
  service named `postgres`, and the identifier of its container
- **WHEN** `duq install` runs in an empty directory with `COMPOSE_PROJECT_NAME=P` in its environment
- **THEN** it exits with a non-zero status and an error that names `P`, the container of `postgres` of `P` has the
  identifier it had, and `docker compose ls --all` names for `P` the one configuration file it named

### Requirement: The QR code of the pairing follows the size the terminal reports

On a terminal that shows colours, the pairing SHALL draw the QR code of its link under the hint line for the size
Bubble Tea tells the program of the wait, at its start and at every change, and SHALL draw it when that size has
room for it. Duq SHALL read no size of a terminal itself; Bubble Tea takes `COLUMNS` and `LINES`, or 80 by 24, for a
dimension the terminal reports as zero. A pairing in a container that Docker Compose sized after it started SHALL
thus show the QR code.

#### Scenario: A clean installation shows the QR code of the pairing
- **GIVEN** the production server without an installation, and the install command on a colour terminal of at
  least 100 columns and 40 rows
- **WHEN** the installer reaches the pairing
- **THEN** the QR code of the pairing link is drawn under the hint line

#### Scenario: Pipeline: The pairing draws nothing before it is told the size of the terminal
- **GIVEN** a running wait of the pairing
- **WHEN** it is drawn before the terminal's size is told, and after
- **THEN** it draws nothing first, and then what stays above the wait with the wait under it

#### Scenario: Pipeline: The QR code of the pairing follows the size of the terminal
- **GIVEN** the wait of a pairing on a colour terminal
- **WHEN** its program is told a terminal of 80 columns and 20 rows, then one of 120 columns and 40 rows
- **THEN** it draws no QR code for the first, and the QR code of the link for the second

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

### Requirement: The installer's programs are given the machine's variables only

A program the installer starts (Docker, Docker Compose, the installer of a runtime, `duq-node install`, the
`duq install` of a deployment) SHALL be given the installer's environment without every variable whose name starts
with `DUQ_` or `COMPOSE_`, and besides it only what the installer names for that program: `DUQ_IMAGE` for the
`duq install` of a deployment, `HOME` for the installer of a runtime. Docker Compose SHALL thus read every variable
of the stack from `.env` alone.

#### Scenario: Pipeline: A variable of Duq in the installer's environment reaches no program it starts
- **GIVEN** an environment that holds `PATH`, `HOME`, `DOCKER_HOST`, `DUQ_HTTP_PORT`, `DUQ_TELEGRAM_BOT_TOKEN` and
  `COMPOSE_PROFILES`
- **WHEN** the environment of the installer's programs is made of it
- **THEN** it holds `PATH`, `HOME` and `DOCKER_HOST` with their values, and no other variable

#### Scenario: A switch of the engine in the chat keeps the image of the installation
- **GIVEN** the production installation on the commit `H`
- **WHEN** the owner switches the engine with `/engine` and switches it back
- **THEN** each switch is answered, `GET /health` reports `H` after each, and `.env` holds the `DUQ_IMAGE` it held

### Requirement: The variables the installer reads and where its commands work

The installer SHALL read, and never decide: `DUQ_IMAGE` (a reference that ends in `:<tag>`, whose tag `duq deploy`
replaces by the commit), `DUQ_NODE_NAME` and `DUQ_HTTP_PORT` (a port on `127.0.0.1`). `duq install`,
`duq switch` and `duq deploy` SHALL work in the directory their own program lies in; `duq install` has no flag.
`install.sh` SHALL default `DUQ_DIR` to `/opt/duq` and `DUQ_IMAGE` to `ghcr.io/duq-ecosystem/duq:latest`, the value
`.env.example` holds too.

#### Scenario: Pipeline: The install directory is the directory of the program
- **GIVEN** an outside whose program lies at `/srv/duq/duq`
- **WHEN** `duq install` is called through the program's function, and then `duq install --dir /opt/duq`
- **THEN** the first installs into `/srv/duq`, and the second returns 1 with
  `duq: flag provided but not defined: -dir`

### Requirement: The configuration is replaced whole after its checks

`duq install` SHALL replace `compose.yaml` and `.env` one right after the other, once every question of the
configuration is answered and every value checked. A run that ends before SHALL leave both as they were.

#### Scenario: Pipeline: A configuration that fails a check replaces neither file
- **GIVEN** an install directory whose `compose.yaml` holds the text `old` and whose `.env` holds a value the
  installer refuses, a `DUQ_ENGINE` that names no engine adapter
- **WHEN** the installer runs
- **THEN** it fails with an error that names `DUQ_ENGINE`, `compose.yaml` still holds `old`, `.env` is unchanged, and
  nothing of the stack was run

### Requirement: The example names what the install command reads

`.env.example` SHALL name in a comment `DUQ_DIR` and the variable of each channel's credential, which the install
command reads and never writes to `.env`, and SHALL hold `DUQ_ENGINE_URL` empty: the engine adapter is the one
source of its address.

#### Scenario: A clean installation takes the engine's address from the engine
- **GIVEN** the production server without an installation
- **WHEN** the owner runs the install command with the engine `native`
- **THEN** `.env` holds the `DUQ_ENGINE_URL` of the provider and no line of `DUQ_DIR` or of the bot's token that is
  not a comment, and the owner's first message is answered

### Requirement: The port Machine of the installer

`internal/install` SHALL declare `Machine` (`Run`, `Pull`, `CopyProgram`, `Version`) and no port `Core`. `Run` SHALL
start a program in the install directory with the machine's variables and the given ones; a failure names the
command line. `CopyProgram` SHALL put the named program of an image at a path, renamed over it, and leave no
container. `Version` SHALL return the `version` a 200 to `GET` of a path at a port on `127.0.0.1` holds, else an
error naming the path.

#### Scenario: Pipeline: The installer of a runtime runs with the home directory it is given
- **GIVEN** an engine adapter with a runtime that is not installed, and a machine in memory
- **WHEN** the installer runs with the home directory `/home/ann`
- **THEN** the machine was asked to run `sh -c <the adapter's installer>` with `HOME=/home/ann` in `env`, once

#### Scenario: The node's program is taken out of the image
- **GIVEN** a machine and a stack in memory, and a `.env` whose `DUQ_IMAGE` is `registry.example/duq:1`
- **WHEN** the installer reaches the step `Node` in the install directory `/opt/duq`
- **THEN** the machine was asked to copy `duq-node` of `registry.example/duq:1` to `/opt/duq/duq-node`, before it was
  asked to run that file, and the stack was asked no `cp`

#### Scenario: Pipeline: A deployment reads the versions through the machine
- **WHEN** a commit is pushed to `master` and the pipeline deploys it
- **THEN** the step of the deployment ends with 0 after `duq deploy` has read the commit as the version of
  `GET /health` and of `GET /nodes/<DUQ_NODE_NAME>`

### Requirement: The use cases of internal/provision
`provision.Credential` SHALL be the one read of a channel's kept credential. `CredentialAccepted` SHALL be the one
question to the platform about it, asked by `duq credential --accepted` alone. `NodeKey` SHALL keep `Key.Hash` of a
`nodes.Key` under `secrets.Node` of a `nodes.Name` and check nothing. `SignIn` SHALL show the steps an adapter
declares of its runtime's own sign-in, run that once on the owner's terminal, then call the adapter's `Login` once;
the screen's question alone asks again.

#### Scenario: Pipeline: The core and the status read the channel's credential by one function
- **GIVEN** a store in memory without a credential of the default channel, and then with one
- **WHEN** `duq credential --status`, `duq credential --accepted` and the core are each called through the program's
  function
- **THEN** without a credential the status answers no and the core ends with
  `duq: the channel <name> has no credential; run the install command on the server`; with one the status answers
  yes and asks no platform, `--accepted` asks the platform about it, and the core builds its channel from it

#### Scenario: Pipeline: The steps are shown before the runtime's sign-in, and Duq's question follows it
- **GIVEN** an adapter that declares a step, a runtime's own sign-in and a question, and a screen in memory
- **WHEN** `provision.SignIn` runs it; again with a runtime's sign-in that fails; and again for an adapter without a
  runtime's sign-in
- **THEN** the first shows the step, runs the runtime's sign-in and asks the question on that screen, in this order;
  the second ends with the runtime's failure before the question; the third asks the question alone

### Requirement: The install command asks nothing about an address

The installer SHALL ask only: the channel, the channel's credential, the engine when it is not given, the engine's
sign-in, and the pairing. It SHALL ask, print and keep nothing of a public address, a domain or a port of the
machine, and SHALL install the same way on a machine without a public address.

#### Scenario: The owner installs Duq on a machine without a public address
- **GIVEN** a machine the internet cannot reach, with Docker, behind a router that forwards no port to it
- **WHEN** the owner runs the install command of `README.md` there with the engine `native`
- **THEN** the owner was asked the channel, the bot's token, the provider's key and to open the pairing link, and
  nothing else, and Duq greets the owner in Telegram

#### Scenario: Pipeline: The installer asks the questions of the first versions
- **GIVEN** an empty install directory and an installer on a plain screen in memory
- **WHEN** it runs and every question is answered
- **THEN** the questions asked were `Channel`, `Engine`, the channel's credential and the engine's sign-in, in this
  order, and the screen was told no line that holds `address` or `Forward`

### Requirement: The variables of the public address leave an installation

The installer SHALL write no `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_HOST`, `DUQ_PUBLIC_EDGE` or `DUQ_PUBLIC_PORT` into `.env`:
an installation that has them loses them at its next run, by the rule that `.env` holds exactly the variables of
`.env.example`, and keeps every other value. It SHALL start the stack with `--remove-orphans`, so that a container of
a service `compose.yaml` no longer names is removed.

#### Scenario: Pipeline: The variables of the public address leave .env
- **GIVEN** an install directory whose `.env` holds every variable of `.env.example`, and
  `DUQ_PUBLIC_URL=https://duq.example`, `DUQ_PUBLIC_HOST=duq.example`, `DUQ_PUBLIC_EDGE=true` and
  `DUQ_PUBLIC_PORT=8081`
- **WHEN** the installer runs with no input
- **THEN** it asks nothing, `.env` holds none of the four and every other value it held, and the stack was started
  with `up -d --wait --remove-orphans`

#### Scenario: An upgrade removes the edge of an installation that ran it
- **GIVEN** an installation whose stack runs the service `edge`
- **WHEN** the install command of `README.md` is run there again
- **THEN** no container of `edge` exists, nothing of the stack listens on the ports 80 and 443, and Duq answers the
  owner's message

### Requirement: The package internal/provision

`internal/provision` SHALL hold the use cases of the commands the installer runs in a container: the status and the
keeping of a channel's credential, the keeping of a node's key, and the sign-in of the engine. It SHALL import the
standard library, `internal/secrets`, `internal/nodes` and `internal/engine/adapter`, and only `cmd/duq` SHALL
import it.

#### Scenario: Pipeline: The core imports nothing of the installer
- **WHEN** the linter runs over the repository
- **THEN** no file of `cmd/duq` that runs the core imports `internal/install`, and no package imports
  `internal/publicaddress`, which does not exist

### Requirement: The port Screen of the installer asks and steps
`internal/install` SHALL declare `Screen`: `Header`, `Choose`, `Ask`, `Step` and `Done`. Ctrl-C SHALL return
`ErrInterrupted`; the end of a plain screen's input, `ErrNoAnswer`. `Ask` alone SHALL ask until an answer is accepted:
a check's problem is shown under the question, which stays; its error ends it. A `Question` SHALL carry its title,
description, plain prompt and accepted line. `Step` SHALL return its work's error, and after a cancelled context the
context's once the work has returned.

#### Scenario: Pipeline: A question whose check fails ends with its check's error
- **GIVEN** the plain screen and the styled screen
- **WHEN** a question is answered and its check returns an error
- **THEN** the question returns that error and is not asked again

#### Scenario: Pipeline: The installer writes nothing past its screen
- **WHEN** an installer on a screen in memory runs to its end
- **THEN** every line it showed went through the screen, and it wrote nothing to a stream of its own

### Requirement: Only an installer on a terminal asks a system outside Duq about what is kept
In its step `Database` the installer SHALL ask the credential and the sign-in with `--accepted` on a terminal, and
with `--status` without one; the pairing with `--status` in both. Without a terminal it SHALL neither ask nor run the
sign-in of an engine whose adapter keeps no sign-in. `duq deploy` and the installation it starts run without a
terminal: they SHALL ask neither the channel's platform nor the engine's runtime or provider.

#### Scenario: Pipeline: On a terminal the installer asks the platform and the engine
- **GIVEN** an installation on an engine with a runtime, and a stack in memory whose statuses are yes
- **WHEN** the installer runs with a terminal
- **THEN** the stack was asked `credential --accepted` in the service `duq`, `pair --status` there and
  `login --accepted` in the service `engine`, and no other status

#### Scenario: Pipeline: Without a terminal the installer reads what Duq keeps
- **GIVEN** the same installation and stack
- **WHEN** the installer runs without a terminal
- **THEN** the stack was asked `credential --status`, `pair --status` and `login --status`, and no `--accepted`

#### Scenario: Pipeline: An engine that keeps no sign-in is signed in on a terminal only
- **GIVEN** an installation on an engine with a runtime whose adapter keeps nothing of its sign-in, and a stack in
  memory whose status of `login` is no
- **WHEN** the installer runs with a terminal, and without one
- **THEN** with a terminal the stack was asked `login --accepted` and ran the dialogue `login` in the service
  `engine`; without one it was asked no status of `login` and ran no sign-in, and the installer started the stack

#### Scenario: An upgrade on a terminal over an accepted credential asks nothing
- **GIVEN** the production installation, paired, with a credential Telegram accepts and a signed-in engine
- **WHEN** the install command runs on a terminal
- **THEN** it ends with `Duq is installed.` without a question

### Requirement: Every question of a terminal is one drawing

On a terminal every question of the installer and of `duq login` SHALL be drawn one way: a menu or a field with
the help of its keys; while a submitted answer is checked, the field stays and the spinner turns under it
beside `Checking the answer`, and no key but Ctrl-C is taken; a refused answer stays in the field with the refusal
under it after ` *`; an accepted answer leaves the line `✓ <accepted>` in place of the field. Each answer SHALL be
checked once, without the spaces around it.

#### Scenario: Pipeline: The check of an answer is shown under the field while it runs
- **GIVEN** the styled token field on a terminal and a check that waits
- **WHEN** ` good ` and Enter are typed, keys are typed while the check waits, and the check then accepts
- **THEN** while the check waits the screen shows the duck beside `Checking the answer` under the field, which
  stays; the check was asked once, of `good`; the answer is `good`; and neither the field nor `Checking the answer`
  is left on the screen

#### Scenario: Pipeline: Ctrl-C while an answer is checked stops the check
- **GIVEN** the styled token field on a terminal and a check that waits for its context
- **WHEN** an answer and Enter are typed, and Ctrl-C is pressed under `Checking the answer`
- **THEN** the question ends with `ErrInterrupted` after the check has returned

#### Scenario: Pipeline: An answered menu leaves a check mark with the option
- **GIVEN** the styled engine menu on a terminal with the options `one`, `two` and `three`
- **WHEN** arrow-down and Enter are pressed
- **THEN** the screen shows `✓ Engine: two` and no option of the menu

#### Scenario: A refused token of the installer stays in its field
- **GIVEN** the install command of `README.md` on a terminal of a machine without an installation
- **WHEN** the owner types a token Telegram does not know into the field `Telegram bot token`, then the bot's token
- **THEN** the terminal shows `Telegram refused this token.` under the field, which stays with the first answer,
  then `✓ Telegram bot token`, and the installer goes on to the menu `Engine`

### Requirement: The installer provisions and installs duq nest
The installer SHALL provision `DUQ_NEST_KEY` with the core via `duq nest --key --tls-pin`, start the stack, and install and start `duq-nest.service` via `duq nest install --env-file .env`. When upgrading an installation that still has `DUQ_NODE_NAME` in `.env`, it SHALL also retire the legacy server node from the core (`duq node --remove --name <legacy>`).

#### Scenario: Install starts the stack and the nest service
- **WHEN** `duq install` runs with valid configuration
- **THEN** it provisions `DUQ_NEST_KEY` via `duq nest --key --tls-pin`
- **AND** runs `duq nest install --env-file .env`
- **AND** `duq-nest.service` is installed without copying `duq-node`

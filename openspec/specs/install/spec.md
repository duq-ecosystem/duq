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

Before it starts the core the installer SHALL start the database and ask the engine whether it is signed in and, when
it is not, SHALL run the engine's sign-in on its own terminal: `duq login` in the container of the service `engine`
for an engine with a runtime, and in the core's container otherwise. `duq login --status` SHALL exit with 0 when the
runtime is signed in and with 1 when it is not. `COMPOSE_PROFILES` SHALL be `runtime` for an engine with a runtime,
else empty.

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
- **GIVEN** a signed-in runtime
- **WHEN** `duq login --status` runs
- **THEN** it exits with 0

#### Scenario: Login status of a signed-out runtime
- **GIVEN** a signed-out runtime
- **WHEN** `duq login --status` runs
- **THEN** it exits with 1 and prints nothing to standard error

#### Scenario: Pipeline: The installer chooses the service and the profile by the engine
- **WHEN** the installer runs for each registered engine adapter in turn
- **THEN** for an adapter with a runtime it has run `login --status` in the service `engine` and written
  `COMPOSE_PROFILES=runtime`, and for an adapter without one it has run it in the service `duq` and written an empty
  `COMPOSE_PROFILES`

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
- **THEN** it exits with 2 and standard error is `duq: DUQ_ENGINE: no engine adapter named "nothing"`

#### Scenario: Failed login status fails the install
- **GIVEN** a `duq login --status` that exits with 2
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status after the line `duq: <error>` of the status, and has neither run the
  sign-in nor started the stack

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
- **WHEN** the pipeline deploys this change, without a terminal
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
`Telegram refused this token.` under the field, which stays for the next answer.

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
When its standard input or its standard output is not a terminal, the installer SHALL print the questions as lines
(`<n>) <channel>`, `Channel [1-<n>]: `, the channel's credential prompt, `<n>) <engine>`, `Engine [1-<n>]: `), the
line of the channel's check for a refused credential, the output of every command it runs as that command prints it,
and the closing line `Duq is installed.`, and nothing else of its own.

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

### Requirement: The styled dialogue leaves the terminal when it returns
When a question or a step of the styled dialogue returns, nothing the dialogue started SHALL still use the terminal, so
the caller may close the terminal as soon as it returns.

#### Scenario: Pipeline: Ctrl-C at the engine menu leaves the terminal
- **GIVEN** the styled engine menu on a terminal
- **WHEN** Ctrl-C is pressed and the terminal is closed as soon as the question returns
- **THEN** the race detector reports no data race in `go test -race -count=400 -timeout=40m -run 'TestCtrlC'` of
  `internal/install/screen`, and every pipeline run's tests under the race detector pass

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

### Requirement: An engine without a runtime leaves no runtime's service
When the chosen engine has no runtime, the installer SHALL remove the container of the runtime's service before it
starts the stack, so that no container of it exists after the run.

#### Scenario: Switching back to an engine without a runtime removes the runtime's service
- **GIVEN** the production installation with the engine `claude`, whose runtime's service runs
- **WHEN** the install command of `README.md` is run with `DUQ_ENGINE=native`
- **THEN** no container of the service `engine` exists, and the owner's next message is answered

#### Scenario: Pipeline: The start of an engine without a runtime removes the runtime's service first
- **WHEN** the installer starts the stack for each engine adapter in turn
- **THEN** for an adapter without a runtime its first command is
  `docker compose --project-directory <dir> --profile runtime rm --stop --force engine`, and for an adapter with a
  runtime there is no such command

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

### Requirement: Ctrl-C at a line with the duck is the terminal's SIGINT
Ctrl-C at a line with the duck SHALL be the SIGINT of the terminal, which stops the line's command and ends the
command that shows the line as an interrupt does: `duq install` with the exit status 130 and `duq: interrupted` once,
on a line of its own.

#### Scenario: Ctrl-C at a step ends the installer
- **GIVEN** the install command on a terminal, at `Database and bus`
- **WHEN** the owner presses Ctrl-C
- **THEN** the terminal shows `duq: interrupted` once, on a line of its own, and the command ends with the status 130

#### Scenario: Pipeline: An interrupted step stops its command first
- **GIVEN** a step on a terminal whose command runs until it is stopped
- **WHEN** the installer's context is cancelled, as the SIGINT of Ctrl-C does
- **THEN** the step returns the cancellation, and only after its command stopped

#### Scenario: Pipeline: Ctrl-C at the database step ends the installer
- **GIVEN** `duq install` on its controlling terminal, over an installation whose owner is known, at `Database and bus`
- **WHEN** Ctrl-C is pressed
- **THEN** it exits with 130, and the terminal shows `duq: interrupted` once, on a line of its own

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

### Requirement: The installer asks for the public address

After the engine's questions the installer SHALL ask `Public address of Duq` unless `.env` holds an address, and
keep the answer as `DUQ_PUBLIC_URL`. The answer may be empty, and input that has ended SHALL be an empty answer; any
other answer than `https://<host>` without a path SHALL be asked for again. For an address the installer SHALL ask
`Does Duq serve this address itself?` and keep the answer as `DUQ_PUBLIC_EDGE`, `true` or `false`.

#### Scenario: The owner gives the installation its address
- **WHEN** the owner runs the install command on production and gives the installation's domain
- **THEN** `.env` holds `DUQ_PUBLIC_URL` with that address, and the stack is up

#### Scenario: Pipeline: An empty address asks nothing more
- **WHEN** the owner leaves `Public address of Duq` empty
- **THEN** `.env` holds `DUQ_PUBLIC_URL=` and `DUQ_PUBLIC_EDGE=false`, and the second question is not asked

#### Scenario: Pipeline: A deployment asks nobody and keeps the installation without an address
- **GIVEN** an installation whose `.env` has no `DUQ_PUBLIC_URL`
- **WHEN** the installer runs with no input, as a deployment runs it
- **THEN** it ends without an error, and `.env` holds `DUQ_PUBLIC_URL=` and `DUQ_PUBLIC_EDGE=false`

#### Scenario: Pipeline: An installation without an address is asked at the next run
- **GIVEN** an installation whose `.env` holds `DUQ_PUBLIC_URL=`
- **WHEN** the owner runs the installer and answers `https://duq.example`, then that Duq does not serve it
- **THEN** `.env` holds `DUQ_PUBLIC_URL=https://duq.example`, and no other question was asked

#### Scenario: Pipeline: An installation with an address is not asked
- **GIVEN** an installation whose `.env` holds `DUQ_PUBLIC_URL=https://duq.example` and `DUQ_PUBLIC_EDGE=true`
- **WHEN** the installer runs
- **THEN** neither question is asked

#### Scenario: Pipeline: A choice that is neither true nor false stops the installer
- **GIVEN** `.env` with `DUQ_PUBLIC_EDGE=yes`
- **WHEN** the installer or `duq switch` runs
- **THEN** it fails and names `DUQ_PUBLIC_EDGE`

#### Scenario: Pipeline: An address that is not one is asked for again
- **WHEN** the owner answers `duq.example`, then `https://duq.example/x`, then `https://duq.example`
- **THEN** the question is asked three times, and `.env` holds `DUQ_PUBLIC_URL=https://duq.example`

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

### Requirement: Duq serves its public address itself, or the owner's web server does
With `DUQ_PUBLIC_EDGE=true` the stack SHALL run the service `edge`, Caddy, which listens on the ports 80 and 443,
obtains the certificate of the address's host and forwards every request to the core's public port. With `false`
the stack SHALL run no such service, and the installer SHALL print
`Forward https://<host>/oauth/ to http://127.0.0.1:<DUQ_PUBLIC_PORT>`. `duq switch` SHALL keep the choice.

#### Scenario: Pipeline: The installer puts the edge in the profiles when Duq serves the address
- **GIVEN** `.env` with `DUQ_ENGINE=antigravity`, `DUQ_PUBLIC_URL=https://duq.example` and `DUQ_PUBLIC_EDGE=true`
- **WHEN** the installer writes the configuration
- **THEN** `COMPOSE_PROFILES` is `runtime,edge` and `DUQ_PUBLIC_HOST` is `duq.example`

#### Scenario: The edge serves the public address
- **GIVEN** the production installation, whose owner answered that Duq serves its public address
- **WHEN** `https://<the production domain>/oauth/client.json` is requested from another machine
- **THEN** the service `edge` of the stack listens on the ports 80 and 443, and the answer is Duq's client document
  over the certificate of that domain

#### Scenario: Pipeline: The owner's web server is told where to forward
- **WHEN** the owner gives `https://duq.example` and answers that Duq does not serve it
- **THEN** the installer prints `Forward https://duq.example/oauth/ to http://127.0.0.1:8081`, and
  `COMPOSE_PROFILES` has no `edge`

#### Scenario: Pipeline: A switch of the engine keeps the edge
- **GIVEN** an installation with `DUQ_PUBLIC_EDGE=true` on the engine `native`
- **WHEN** `duq switch antigravity` runs
- **THEN** `COMPOSE_PROFILES` is `runtime,edge`

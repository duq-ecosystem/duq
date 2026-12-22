## ADDED Requirements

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
keeping of a channel's credential, the keeping of a node's key, and the sign-in repeated after a refusal. It SHALL
import the standard library, `internal/secrets`, `internal/nodes` and `internal/engine/adapter`, and only `cmd/duq`
and the tests of `internal/engine/native` SHALL import it.

#### Scenario: Pipeline: The core imports nothing of the installer
- **WHEN** the linter runs over the repository
- **THEN** no file of `cmd/duq` that runs the core imports `internal/install`, and no package imports
  `internal/publicaddress`, which does not exist

### Requirement: The port Screen of the installer asks and steps

`internal/install` SHALL declare `Screen`: `Dialogue` (`Header`, `Choose`, `Ask`, `Done`) and `Steps` (`Step`). A
question interrupted by Ctrl-C SHALL return `ErrInterrupted`; one of a plain screen whose input ended,
`ErrNoAnswer`. A problem a check returns SHALL ask again with the problem shown; an error of a check ends the
question with it. `Step` SHALL return its work's error, and after a cancelled context the context's error once the
work has returned.

#### Scenario: Pipeline: A question whose check fails ends with its check's error
- **GIVEN** the plain screen and the styled screen
- **WHEN** a question is answered and its check returns an error
- **THEN** the question returns that error and is not asked again

#### Scenario: Pipeline: The installer writes nothing past its screen
- **WHEN** an installer on a screen in memory runs to its end
- **THEN** every line it showed went through the screen, and it wrote nothing to a stream of its own

## MODIFIED Requirements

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

### Requirement: Without a terminal the installer prints plain lines

When its standard input or its standard output is not a terminal, the installer SHALL print each choice as the lines
`<n>) <option>` and `<question> [1-<n>]: ` (`Channel`, `Engine`), the prompt of the channel's credential, the line of
a refused answer, the output of every command it runs as that command prints it, and the closing line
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

### Requirement: The variables the installer decides

Of `.env` the installer SHALL decide: `DUQ_POSTGRES_PASSWORD`, `DUQ_STORE_KEY` and `DUQ_NODE_KEY` (32, 64 and 64
generated hexadecimal digits); `DUQ_DEFAULT_CHANNEL` and `DUQ_ENGINE` (an adapter's name; another stops it, naming
the variable); `DUQ_ENGINE_URL`; `DUQ_ENGINE_RUNTIME` (an executable file, or `/dev/null`); `COMPOSE_PROFILES`, `runtime` for an engine with a
runtime and empty otherwise. No variable has a default in code.

#### Scenario: Pipeline: A default channel that is no adapter stops the installer
- **GIVEN** `.env` with `DUQ_DEFAULT_CHANNEL=pigeon`, which no channel adapter is named
- **WHEN** the installer runs
- **THEN** it fails with an error that names `DUQ_DEFAULT_CHANNEL` and `pigeon`, and has started nothing

## REMOVED Requirements

### Requirement: The installer asks for the public address

**Reason**: The owner's decision of 22.12.2026: an installation needs no address; the browser returns to the hub.
**Migration**: None asked; `DUQ_PUBLIC_URL` and `DUQ_PUBLIC_EDGE` leave `.env` at the next run
(`The variables of the public address leave an installation`).

### Requirement: Duq serves its public address itself, or the owner's web server does

**Reason**: No installation serves an address: the service `edge`, its profile and the forwarding line are deleted.
**Migration**: No Caddy remains; an upgrade removes the container of `edge` (`--remove-orphans`).

### Requirement: The packages internal/provision and internal/publicaddress

**Reason**: `internal/publicaddress` is deleted; its rule is the type `environment.Origin`.
**Migration**: `The package internal/provision`.

### Requirement: The port Screen of the installer

**Reason**: `Tell` and the forwarding line it told are deleted.
**Migration**: `The port Screen of the installer asks and steps`.

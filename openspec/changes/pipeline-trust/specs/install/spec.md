## MODIFIED Requirements

### Requirement: The installer signs the engine in

Before it starts the core the installer SHALL start the database and ask the engine whether it is signed in and, when
it is not, SHALL run the engine's sign-in on its own terminal: `duq login` in the container of the service `engine`
for an engine with a runtime, and in the core's container otherwise. `duq login --status` SHALL exit with 0 when the
runtime is signed in and with 3 when it is not. `COMPOSE_PROFILES` SHALL name `runtime` for an engine with a runtime,
and for no other.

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
- **THEN** it exits with 3 and prints nothing to standard error

#### Scenario: Pipeline: The installer chooses the service and the profile by the engine
- **WHEN** the installer runs on a stack in memory for an engine adapter with a runtime and for one without
- **THEN** for the adapter with a runtime it has asked the status of the sign-in in the service `engine` and written
  a `COMPOSE_PROFILES` that names `runtime`, and for the other it has asked it in the service `duq` and written a
  `COMPOSE_PROFILES` that does not

### Requirement: The package deploy and the install script

The package `deploy` SHALL hold `compose.yaml` and `.env.example` embedded as the strings `Compose` and
`EnvExample`, import the standard library only, and be imported only by `internal/install` and the tests of
`test/compose`. `scripts/install.sh` SHALL be one POSIX `sh` function called on its last line, which checks root and
Docker, takes `duq` out of the image into a file beside its place, renames that file to `<DUQ_DIR>/duq`, and runs
`<DUQ_DIR>/duq install` on the terminal.

#### Scenario: A partly downloaded install script does nothing
- **WHEN** the install command of `README.md` is cut off before the last line of the script reaches `sh`
- **THEN** nothing is pulled, written or started on the machine

#### Scenario: The install command run again replaces the program whole
- **GIVEN** the production installation, whose `duq` is the inode `I`
- **WHEN** the install command of `README.md` is run again
- **THEN** `<DUQ_DIR>/duq` is another inode than `I`, the directory holds no other file than `compose.yaml`, `.env`,
  `duq` and `duq-node`, and the command ends with `Duq is installed.`

### Requirement: The port Stack of the installer

`internal/install` SHALL declare `Stack`, the install directory's stack on Docker Compose: `Compose`, `InCore`,
`Status`, `Dialogue`. `Status` SHALL run `duq <command> --status` in a one-off container of the service: true for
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

### Requirement: The ports Machine and Core of the installer

`internal/install` SHALL declare `Machine` (`Run`, `Pull`, `CopyProgram`) and `Core` (`Version`). `Run` SHALL start a
program in the install directory with the machine's variables and the given variables; a failure names the command
line. `CopyProgram` SHALL put the named program of an image's `/usr/local/bin` at a path, renamed over it, and leave
no container. `Version` SHALL return the `version` a 200 to `GET` of a path at a port on `127.0.0.1` holds, else an
error naming the path.

#### Scenario: Pipeline: The installer of a runtime runs with the home directory it is given
- **GIVEN** an engine adapter with a runtime that is not installed, and a machine in memory
- **WHEN** the installer runs with the home directory `/home/ann`
- **THEN** the machine was asked to run `sh -c <the adapter's installer>` with `HOME=/home/ann` in `env`, once

#### Scenario: Pipeline: The node's program is taken out of the image
- **GIVEN** a machine and a stack in memory, and a `.env` whose `DUQ_IMAGE` is `registry.example/duq:1`
- **WHEN** the installer reaches the step `Node` in the install directory `/opt/duq`
- **THEN** the machine was asked to copy `duq-node` of `registry.example/duq:1` to `/opt/duq/duq-node`, before it was
  asked to run that file, and the stack was asked no `cp`

#### Scenario: Pipeline: A copy of a program interrupted while its container is created leaves no container
- **GIVEN** Docker reached through a proxy that holds back the answer to `docker create` once the daemon has created
  the container
- **WHEN** the copy is interrupted while `docker create` waits for that answer
- **THEN** `CopyProgram` returns an error and the created container no longer exists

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

## ADDED Requirements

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

## REMOVED Requirements

### Requirement: The variables the installer reads and the flags of its commands
**Reason**: its scenario `Pipeline: An install directory that is not absolute is refused` pins the flag `--dir`,
which repeated what `duq switch` and `duq deploy` already take from the place of their program.
**Migration**: the requirement `The variables the installer reads and where its commands work` keeps the variables
and the defaults of `install.sh`; `install.sh` and `duq deploy` run `duq install` without the flag.

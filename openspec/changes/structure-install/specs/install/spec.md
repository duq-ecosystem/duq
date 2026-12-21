## MODIFIED Requirements

### Requirement: The installer writes the configuration

`duq install` SHALL write `compose.yaml` and `.env` into the install directory. `.env` holds exactly the variables of
`.env.example`, in its order. A value is, in this order: for `DUQ_IMAGE` and `DUQ_ENGINE`, the installer's
environment; the existing `.env`; the environment; what the installer finds out; `.env.example`. `COMPOSE_PROFILES`
and `DUQ_PUBLIC_HOST` are computed on every run. `DUQ_STORE_KEY` and `DUQ_POSTGRES_PASSWORD` are generated once.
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

### Requirement: The installer signs the engine in

Before it starts the core the installer SHALL start the database and ask the engine whether it is signed in and, when
it is not, SHALL run the engine's sign-in on its own terminal: `duq login` in the container of the service `engine`
for an engine with a runtime, and in the core's container otherwise. `duq login --status` SHALL exit with 0 when the
runtime is signed in and with 1 when it is not. `COMPOSE_PROFILES` SHALL name `runtime` for an engine with a runtime,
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
- **THEN** it exits with 1 and prints nothing to standard error

#### Scenario: Pipeline: The installer chooses the service and the profile by the engine
- **WHEN** the installer runs on a stack in memory for an engine adapter with a runtime and for one without
- **THEN** for the adapter with a runtime it has asked the status of the sign-in in the service `engine` and written
  a `COMPOSE_PROFILES` that names `runtime`, and for the other it has asked it in the service `duq` and written a
  `COMPOSE_PROFILES` that does not

### Requirement: Without a terminal the installer prints plain lines

When its standard input or its standard output is not a terminal, the installer SHALL print each choice as the lines
`<n>) <option>` and `<question> [1-<n>]: ` (`Channel`, `Engine`, `Does Duq serve this address itself?`), the prompt
of the channel's credential and of the public address, the line of a refused answer, the forwarding line of the
public address, the output of every command it runs as that command prints it, and the closing line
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

## REMOVED Requirements

### Requirement: The installer finds the bot

**Reason**: its scenario said that `.env` holds the token, which the code never writes: the credential goes to the
store of secrets, and a kept one that the platform accepts is not asked for at all.

**Migration**: the requirement `The installer gives the channel's credential to the store of secrets` states the
question, the refusal and where the credential is kept.

### Requirement: The installer pairs the owner

**Reason**: the owner decided on 21.12.2026 that the pairing by the old owner variable is cut: every installation
keeps its owner in the database, and no installation holds `DUQ_TELEGRAM_OWNER_ID`.

**Migration**: the requirement `The installer pairs the owner once` keeps the pairing by the link and the status
check; the scenarios of the old variable are gone with it.

### Requirement: The styled dialogue leaves the terminal when it returns

**Reason**: its scenario demanded a run of 400 repetitions that no pipeline makes.

**Migration**: the requirement `The styled dialogue has left the terminal when it returns` keeps the rule, shown by
the test of every pipeline run under the race detector.

### Requirement: An engine without a runtime leaves no runtime's service

**Reason**: its pipeline scenario compared a command line of Docker Compose with its copy.

**Migration**: the requirement `An engine without a runtime leaves no service of a runtime` states the order on the
port of the stack and keeps the scenario of the production installation.

### Requirement: Ctrl-C at a line with the duck is the terminal's SIGINT

**Reason**: two of its scenarios named a step `Database and bus` that does not exist; the step is `Database`.

**Migration**: the requirement `Ctrl-C at a line with the duck is the SIGINT of the terminal` keeps the rule with
the step named as it is.

## ADDED Requirements

### Requirement: The installer gives the channel's credential to the store of secrets

In the step `Database` the installer SHALL run `duq credential --status` in the core's container, and SHALL ask
nothing when the store of secrets keeps a credential the platform accepts. Otherwise it SHALL take the credential
from the variable the channel's adapter names in the installer's environment, or ask with the adapter's question
until the adapter's check accepts the answer, and SHALL give it to `duq credential` in the core's container on
standard input and in no argument.

#### Scenario: A token Telegram refuses is asked for again
- **WHEN** the install command runs on a clean machine, `telegram` is chosen, a token that Telegram refuses is
  entered, and then a valid one
- **THEN** the installer shows `Telegram refused this token.` and asks again
- **AND** the store of secrets keeps the valid token under `channel/telegram`, and `.env` holds no token

#### Scenario: Pipeline: A credential the store keeps and the platform accepts is not asked for
- **GIVEN** a stack in memory whose `duq credential --status` answers that the credential is kept
- **WHEN** the installer runs with an empty standard input
- **THEN** it asks nothing about the credential and gives the core none

#### Scenario: Pipeline: The credential reaches the core on standard input only
- **GIVEN** a stack in memory whose `duq credential --status` answers that no credential is kept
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

The capability SHALL be built of: `internal/install`, the use cases install, switch and deploy;
`internal/install/screen`, the installer's terminal; `internal/install/compose`, what the installer does outside
its process; `internal/provision`, what `duq credential`, `duq node` and `duq login` do in a container;
`internal/publicaddress`, the form of a public address; `deploy`, the two embedded files of an installation; and
`scripts/install.sh`. `cmd/duq` wires them and holds no use case of them.

#### Scenario: Pipeline: The linter holds the imports of the packages of install
- **WHEN** the linter runs over the repository
- **THEN** each package named here has one strict rule of its own that allows exactly the imports its requirement
  below names, and the run is green

### Requirement: The package internal/install

`internal/install` SHALL import the standard library without `os/exec`, `net` and `net/http`, and `deploy`,
`internal/atomicfile`, `internal/publicaddress`, `internal/engine/adapter` and `internal/channel/adapter`. It SHALL
reach the terminal, Docker and the installed core only through its ports, and the adapters by the two maps of its
options, and SHALL read no environment but the lookup it is given. Its importers are `cmd/duq`,
`internal/install/screen` and `internal/install/compose`.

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

### Requirement: The packages internal/provision and internal/publicaddress

`internal/provision` SHALL hold the use cases of the commands the installer runs in a container: the status and the
keeping of a channel's credential, the keeping of a node's key, and the sign-in repeated after a refusal. It SHALL
import the standard library, `internal/secrets`, `internal/nodes` and `internal/engine/adapter`; `cmd/duq` alone
imports it. `internal/publicaddress` SHALL hold `Valid(address string) bool` on the standard library only, for
`cmd/duq` and `internal/install`.

#### Scenario: Pipeline: The core does not import the installer for its own configuration
- **WHEN** the core reads `DUQ_PUBLIC_URL=https://duq.example/x`
- **THEN** it refuses the value by `publicaddress.Valid`, and no file of `cmd/duq` that runs the core imports
  `internal/install`

### Requirement: The package deploy and the install script

The package `deploy` SHALL hold `compose.yaml` and `.env.example` embedded as the strings `Compose` and
`EnvExample`, import the standard library only, and be imported only by `internal/install` and the tests of
`test/compose`. `scripts/install.sh` SHALL be one POSIX `sh` function called on its last line, which checks root and
Docker, takes `duq` out of the image and runs `duq install --dir <DUQ_DIR>` on the terminal.

#### Scenario: A partly downloaded install script does nothing
- **WHEN** the install command of `README.md` is cut off before the last line of the script reaches `sh`
- **THEN** nothing is pulled, written or started on the machine

### Requirement: The port Screen of the installer

`internal/install` SHALL declare `Screen`, the interfaces `Dialogue` and `Steps` together. A question interrupted by
Ctrl-C SHALL return `ErrInterrupted`; a question of a plain screen whose input ended SHALL return `ErrNoAnswer`. A
problem returned by a `Check` SHALL ask the question again with the problem shown; an error of a `Check` SHALL end
the question with that error. `Step` SHALL return the error of `run`, and after a cancelled
context the context's error once `run` has returned.

```go
type Dialogue interface {
	Header() error
	Choose(ctx context.Context, question string, options []Option) (string, error)
	Ask(ctx context.Context, question Question, check Check) (string, error)
	Tell(line string) error
	Done(title, note string) error
}
type Steps interface {
	Step(ctx context.Context, title string, run func(ctx context.Context, stdout, stderr io.Writer) error) error
}
type Option struct{ Name, Description string }
type Question struct{ Title, Description, Prompt string }
type Check func(ctx context.Context, answer string) (problem string, err error)
```

#### Scenario: Pipeline: A question whose check fails ends with the error of the check
- **GIVEN** the plain screen and the styled screen
- **WHEN** a question is answered and its check returns an error
- **THEN** the question returns that error and is not asked again

#### Scenario: Pipeline: The forwarding line is told through the screen
- **WHEN** the owner gives `https://duq.example` to an installer on a screen in memory and answers that Duq does not
  serve it
- **THEN** the screen was told `Forward https://duq.example/oauth/ to http://127.0.0.1:8081` by `Tell`, and the
  installer wrote nothing to a stream of its own

### Requirement: The screens of the pairing and of a sign-in

The screen of the pairing and the screen of a sign-in SHALL be interfaces declared by the code that calls them:
`provision.Screen` for a sign-in; the pairing's caller in `cmd/duq` uses the method set `screen.ForPairing`
returns. `internal/install/screen` imports neither caller. `Refused` SHALL show the text of a refused attempt above the next
question; `Wait` SHALL show the line `run` returned, and nothing of its own when `run` failed on a plain screen.

```go
// internal/provision
type Screen interface {
	Ask(ctx context.Context, question string) (string, error) // never empty; install.ErrInterrupted on Ctrl-C
	Check(ctx context.Context, run func(ctx context.Context) error) error
	Refused(ctx context.Context, text string) error
}
// the pairing's dialogue
type Pairing interface {
	Link(ctx context.Context, prompt, link string) error
	Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error
}
```

#### Scenario: Pipeline: A refused sign-in is shown and tried again
- **GIVEN** a sign-in whose first attempt ends with a refusal of the text `The provider refused the key.` and whose
  second succeeds
- **WHEN** `provision.SignIn` runs it on a screen in memory
- **THEN** the screen was told `The provider refused the key.` by `Refused` once, and the sign-in returns no error

### Requirement: The port Stack of the installer

`internal/install` SHALL declare `Stack`, the stack of the install directory on Docker Compose. `Status` SHALL run
`duq <command> --status` in a one-off container of the service and return true for the exit status 0 and false
for 1; any other end is an error that names the command. `Dialogue` SHALL run `duq <command>` there on the
installer's terminal and return `ErrDialogueInterrupted` for the exit status 130. `InCore` SHALL give `stdin` on
standard input.

```go
type Stack interface {
	Compose(ctx context.Context, args []string, stdout, stderr io.Writer) error
	InCore(ctx context.Context, stdin string, args ...string) error
	Status(ctx context.Context, service, command string, stdout, stderr io.Writer) (bool, error)
	Dialogue(ctx context.Context, service, command string) error
}
```

#### Scenario: Pipeline: A status that is neither yes nor no stops the installer
- **GIVEN** a stack in memory whose `Status` of `login` returns an error
- **WHEN** the installer runs
- **THEN** it fails with that error, and has run neither the sign-in nor the start of the stack

#### Scenario: Pipeline: An interrupted dialogue in the container ends the installer as an interruption
- **GIVEN** a stack in memory whose `Dialogue` of `pair` returns `ErrDialogueInterrupted`
- **WHEN** the installer runs
- **THEN** it returns `ErrDialogueInterrupted`, and has not started the stack

### Requirement: The ports Machine and Core of the installer

`internal/install` SHALL declare `Machine`, the host's programs and Docker's images, and `Core`, the installed
core. `Run` SHALL start `program` in the install directory with the installer's environment and `env`; a
failure names the command line. `CopyProgram` SHALL put `/usr/local/bin/duq` of `image` at `path` and
leave no container. `Version` SHALL return the `version` that `GET` of `path` at the port on `127.0.0.1` answers
with the status 200, and an error that names `path` otherwise.

```go
type Machine interface {
	Run(ctx context.Context, env []string, stdout, stderr io.Writer, program string, args ...string) error
	Pull(ctx context.Context, image string) error
	CopyProgram(ctx context.Context, image, path string) error
}
type Core interface {
	Version(ctx context.Context, port, path string) (string, error)
}
```

#### Scenario: Pipeline: The installer of a runtime runs with the home directory it is given
- **GIVEN** an engine adapter with a runtime that is not installed, and a machine in memory
- **WHEN** the installer runs with the home directory `/home/ann`
- **THEN** the machine was asked to run `sh -c <the adapter's installer>` with `HOME=/home/ann` in `env`, once

### Requirement: What install stores

The capability SHALL have no table. An installation is these files of the install directory, each replaced whole
through `internal/atomicfile`: `compose.yaml` and `.env` (mode `0600`), written by `duq install`; `duq` (mode
`0755`), put there by `install.sh` and replaced by `duq deploy`; `duq-node`, copied out of the core's container.
`.env` holds three secrets and no other: `DUQ_POSTGRES_PASSWORD`, `DUQ_STORE_KEY` and `DUQ_NODE_KEY`. `duq
credential` keeps the secret `channel/<adapter>`.

#### Scenario: An installation is the files of its directory
- **WHEN** the install command of `README.md` has run on the production server
- **THEN** the install directory holds `compose.yaml`, `.env` with the mode `0600`, `duq` and `duq-node`, the table
  `secrets` holds the row `channel/telegram`, and no table of the database belongs to the installer

### Requirement: The variables the installer decides

Of `.env` the installer SHALL decide: `DUQ_POSTGRES_PASSWORD`, `DUQ_STORE_KEY` and `DUQ_NODE_KEY` (32, 64 and 64
generated hexadecimal digits); `DUQ_DEFAULT_CHANNEL` and `DUQ_ENGINE` (an adapter's name; another stops it, naming
the variable); `DUQ_ENGINE_URL`; `DUQ_ENGINE_RUNTIME` (an executable file, or `/dev/null`); `COMPOSE_PROFILES`;
`DUQ_PUBLIC_URL` (empty or `https://<host>`); `DUQ_PUBLIC_HOST`; `DUQ_PUBLIC_EDGE` (`true` or `false`; another
stops it). No variable has a default in code.

#### Scenario: Pipeline: A default channel that is no adapter stops the installer
- **GIVEN** `.env` with `DUQ_DEFAULT_CHANNEL=pigeon`, which no channel adapter is named
- **WHEN** the installer runs
- **THEN** it fails with an error that names `DUQ_DEFAULT_CHANNEL` and `pigeon`, and has started nothing

### Requirement: The variables the installer reads and the flags of its commands

The installer SHALL read, and never decide: `DUQ_IMAGE` (a reference that ends in `:<tag>`, whose tag `duq deploy`
replaces by the commit), `DUQ_NODE_NAME`, `DUQ_HTTP_PORT` and `DUQ_PUBLIC_PORT` (ports on `127.0.0.1`). `duq install`
SHALL refuse a `--dir` that is absent or not absolute. `install.sh` SHALL read `DUQ_IMAGE` and `DUQ_DIR`, which
are `ghcr.io/duq-ecosystem/duq:latest` and `/opt/duq` when unset: the script is the one place of the two values.

#### Scenario: Pipeline: An install directory that is not absolute is refused
- **WHEN** `duq install` runs without `--dir`, and with `--dir opt/duq`
- **THEN** each exits with a non-zero status, the first with `duq: --dir is required` and the second with
  `duq: --dir must be an absolute path: opt/duq`

### Requirement: The libraries of install

The capability SHALL use: `charm.land/huh/v2` (menus and fields), `charm.land/bubbletea/v2` and
`charm.land/bubbles/v2` (the line with the duck), `charm.land/lipgloss/v2` and
`github.com/charmbracelet/colorprofile` (colours), `github.com/boombuler/barcode` (the QR code), `golang.org/x/term`
(the terminal's size). By hand, on purpose: the reader of `.env` (ten lines; `compose-go` brings three libraries),
the OSC 8 hyperlink (lipgloss ends it with BEL), the line with the duck (it has no input).

#### Scenario: Pipeline: The line with the duck is a program without input
- **GIVEN** a step on a terminal
- **WHEN** it runs and ends while keys are typed
- **THEN** the step has read none of them: the next question receives them

### Requirement: The budget of install

The working code of the capability (lines of `*.go` outside `_test.go` that are neither blank nor a comment) SHALL
be at most: `internal/install` 601, `internal/install/screen` 489, `internal/install/compose` 134,
`internal/provision` 55, `internal/publicaddress` 6, `deploy` 4; 1 289 together. The tests SHALL be at most:
`internal/install` 630, `internal/install/screen` 993 with `screentest`, any other as many lines as its working
code; `internal/install/compose` and `deploy` have none.

#### Scenario: The lines of install are counted when a change is read
- **WHEN** a change that touches a package of this capability is read before its merge
- **THEN** the count of each package's working lines and of its test lines, before and after, is in the pull
  request, and none is above its number here

## ADDED Requirements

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

## MODIFIED Requirements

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

### Requirement: The use cases of internal/provision
`provision.Credential` SHALL be the one read of a channel's kept credential, for the status of a credential,
`CredentialAccepted`, `KeepCredential` and the core. `CredentialAccepted` SHALL be the one question to the platform
about a kept credential, asked by `duq credential --accepted` alone. `NodeKey` SHALL keep `Key.Hash` of a `nodes.Key`
under `secrets.Node` of a `nodes.Name` and check nothing. `SignIn` SHALL ask again after a refusal.

#### Scenario: Pipeline: The core and the status read the channel's credential by one function
- **GIVEN** a store in memory without a credential of the default channel, and then with one
- **WHEN** `duq credential --status`, `duq credential --accepted` and the core are each called through the program's
  function
- **THEN** without a credential the status answers no and the core ends with
  `duq: the channel <name> has no credential; run the install command on the server`; with one the status answers
  yes and asks no platform, `--accepted` asks the platform about it, and the core builds its channel from it

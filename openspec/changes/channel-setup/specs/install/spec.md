## MODIFIED Requirements

### Requirement: Duq greets its owner at its first start

Without an owner in the database the core SHALL NOT start. Once its engine is signed in it SHALL send
`Duq is installed and ready. Write to me here.` to the owner's account in every channel through which it has not done
so, and SHALL record each delivery as an event `owner.greeted` with the data `{"channel": "<name>"}`, only after the
channel accepted it. An unsent greeting SHALL stop the core with `duq: greet the owner through <channel>: <error>`.

#### Scenario: Duq greets its owner at the first start
- **GIVEN** a database with an owner, an empty journal and a signed-in engine
- **WHEN** the core starts
- **THEN** the owner receives `Duq is installed and ready. Write to me here.`
- **AND** the journal holds one `owner.greeted` with the data `{"channel": "telegram"}`

#### Scenario: Duq greets its owner after the sign-in
- **GIVEN** a database with an owner, an empty journal and a signed-out engine
- **WHEN** the core starts and the owner completes the sign-in in the channel
- **THEN** the owner receives `Signed in.` and then `Duq is installed and ready. Write to me here.`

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
failed so SHALL receive `Turn failed: the engine is signed out.`, and the sign-in SHALL start in the default channel.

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
- **THEN** the owner receives `Turn failed: the engine is signed out.` and the first message of the sign-in

### Requirement: Login status tells an error from a signed-out runtime

`duq login --status` SHALL exit with 2 and one line `duq: <error>` on standard error when it cannot tell whether the
runtime is signed in. The installer SHALL follow the sign-in only when the status is 1; any other non-zero status SHALL
end the installer with a non-zero status, after the output of `duq login --status`.

#### Scenario: Login status reports an error
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** `duq login --status` runs
- **THEN** it exits with 2 and standard error is `duq: DUQ_ENGINE: no engine adapter named "nothing"`

#### Scenario: Failed login status fails the install
- **GIVEN** a `duq login --status` that exits with 2
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status after the line `duq: <error>` of the status, and has not started the stack

## REMOVED Requirements

### Requirement: The installer signs the engine in
**Reason**: The installer runs no sign-in: the core signs its engine in through the default channel.
**Migration**: Requirements `The core signs its engine in through the default channel` and `The installer follows
the sign-in` of `channel-setup`; `duq login --status` stays, under `Login status tells an error from a signed-out
runtime`.

### Requirement: A dialogue in the container has the installer's terminal
**Reason**: The engine's sign-in is no longer a dialogue in a container; only the pairing is.
**Migration**: Requirement `The pairing in the container has the installer's terminal`; Ctrl-C while the installer
follows the sign-in is in `channel-setup`.

## ADDED Requirements

### Requirement: The pairing in the container has the installer's terminal
The pairing SHALL pass through on the terminal without progress lines of Docker Compose, in a terminal of the kind of
the installer's (`TERM`). A pairing that ends with the exit status 130 SHALL end the installer as an interruption:
with the exit status 130 and no line of the installer's own, so that the line `duq: interrupted` the command in the
container printed is the only one, on a line of its own. The engine's sign-in is no dialogue in a container: the core
leads it in the default channel.

#### Scenario: Ctrl-C in the pairing ends the installer with one line
- **GIVEN** the install command on a terminal, waiting with `Waiting for you in Telegram`
- **WHEN** the owner presses Ctrl-C
- **THEN** the terminal shows `duq: interrupted` once, on a line of its own, the command ends with the status 130,
  and no owner is stored

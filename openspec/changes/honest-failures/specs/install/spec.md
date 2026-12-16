## ADDED Requirements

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

## MODIFIED Requirements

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

At start the core SHALL send `Duq is installed and ready. Write to me here.` to the owner through every channel
through which it has not done so, and SHALL record each delivery in the journal as an event `owner.greeted` with the
data `{"channel": "<name>"}`, only after the channel accepted it. A greeting that could not be sent SHALL stop the
start with `duq: greet the owner through <channel>: <error>` and exit code 1.

#### Scenario: Duq greets its owner at the first start
- **GIVEN** an empty database
- **WHEN** the core starts
- **THEN** the owner receives `Duq is installed and ready. Write to me here.`
- **AND** the journal holds one `owner.greeted` with the data `{"channel": "telegram"}`

#### Scenario: Duq greets its owner once
- **GIVEN** a core that has greeted its owner
- **WHEN** the core is restarted
- **THEN** the owner receives nothing

#### Scenario: Undelivered greeting stops the start
- **GIVEN** an empty journal and a channel whose sends fail
- **WHEN** the core starts
- **THEN** the start fails with the error of the send, and the journal holds nothing

#### Scenario: Undelivered greeting is sent at the next start
- **GIVEN** an empty database and a Telegram that fails the next send
- **WHEN** the core starts, and its container is then restarted
- **THEN** the first start ends with `duq: greet the owner through telegram: <error>`, and the owner receives the
  greeting once, after the restart

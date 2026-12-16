## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` on its terminal, SHALL take the token the CLI
shows there, and SHALL keep in the database a token that its check accepted. It SHALL ask the owner nothing beyond what
the CLI asks. The engine SHALL be signed in while a token is kept. A step the CLI refuses for its token SHALL fail with
the signed-out error and SHALL remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal and the owner follows the link of the CLI and enters the code the CLI
  asks for
- **THEN** the command ends with `Duq is installed.` without another question, and `duq login --status` exits with 0
- **AND** the table `credentials` holds the token for the engine `claude`, and the owner's next message is answered

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the table `credentials` holds nothing for the engine `claude`

#### Scenario: Login on a narrow terminal keeps the whole token
- **GIVEN** the engine `claude` without a token and a terminal narrower than the token
- **WHEN** the install command runs there and the owner completes the CLI's sign-in
- **THEN** the command ends with `Duq is installed.`, and the owner's next message is answered

### Requirement: The Claude sign-in checks the token
`duq login` with the engine `claude` SHALL check the token it took by one step of the adapter with it before it keeps
it. When its input is not a terminal, the CLI shows no token, the CLI refuses the token (`authentication_failed`), or
the step fails, `duq login` SHALL exit with a non-zero status and the error, keeping nothing.

#### Scenario: Refused token is asked again at sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token the CLI showed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the table `credentials` holds no token for the engine `claude`

#### Scenario: Sign-in without a terminal fails at once
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs with an input that is not a terminal
- **THEN** it exits with a non-zero status and `the Claude sign-in needs a terminal`, without starting the CLI

## ADDED Requirements

### Requirement: Only an exit of the Claude CLI that the adapter did not ask for is logged
The adapter SHALL write one log record with `"msg":"engine exited"` and the field `status` when a process of the CLI
exits without the adapter having asked it to end. An exit the adapter asked for SHALL write no record: the end of the
process when the engine is closed, after the check of `duq login`, and when the adapter kills the process for a call
that outlasted its time limit or was cancelled, for a refused token, for a tool use, or to start another.

#### Scenario: The sign-in shows no log record
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal and the owner completes the CLI's sign-in
- **THEN** the terminal shows no line with `"msg":"engine exited"` between the CLI's dialogue and `Duq is installed.`

#### Scenario: An unexpected exit of the Claude CLI is logged
- **GIVEN** a running core with the engine `claude` that has answered a message of the owner
- **WHEN** the CLI's process in the core's container is killed from outside
- **THEN** the core's log holds one line with `"msg":"engine exited"` and the field `status`
- **AND** the owner's next message is answered

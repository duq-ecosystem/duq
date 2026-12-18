## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
`duq-engine login` with the engine `claude` SHALL run `claude setup-token` on a pseudo-terminal of the owner's terminal's size,
passing the owner's input and the CLI's output through unchanged, SHALL take the token off the screen the CLI leaves
when it exits, and SHALL keep in the store of secrets a token its check accepted. The engine SHALL be signed in while a token
is kept. A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal, the owner opens the link the CLI shows on its own screen and enters
  the code of the page into the CLI's own field
- **THEN** the command ends with `Duq is installed.` without another question, and `duq-engine login --status` exits with 0
- **AND** the table `secrets` holds the row `engine/claude`, and the owner's next message is answered

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq-engine login --status` exits with 1, and the table `secrets` holds no row `engine/claude`

#### Scenario: Login on a narrow terminal keeps the whole token
- **GIVEN** the engine `claude` without a token and a terminal narrower than the token
- **WHEN** the install command runs there and the owner completes the CLI's sign-in
- **THEN** the command ends with `Duq is installed.`, and the owner's next message is answered

#### Scenario: Pipeline: The token is read off the screen the CLI leaves
- **GIVEN** a screen 40 columns wide on which the CLI drew an earlier frame and then the token broken into rows
- **WHEN** the adapter reads the token off it
- **THEN** it takes the whole token, and from a screen without a token it takes none

### Requirement: Only an exit of the Claude CLI that the adapter did not ask for is logged
The adapter SHALL write one log record with `"msg":"engine exited"` and the field `status` when a process of the CLI
exits without the adapter having asked it to end. An exit the adapter asked for SHALL write no record: the end of the
process when the engine is closed, after the check of `duq-engine login`, and when the adapter kills the process for a call
that outlasted its time limit or was cancelled, for a refused token, for a tool use, or to start another.

#### Scenario: The sign-in shows no log record
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal and the owner completes the CLI's sign-in
- **THEN** the terminal shows no line with `"msg":"engine exited"` between the CLI's dialogue and `Duq is installed.`

#### Scenario: An unexpected exit of the Claude CLI is logged
- **GIVEN** a running core with the engine `claude` that has answered a message of the owner
- **WHEN** the CLI's process in the container of the service `engine` is killed from outside
- **THEN** the log of the service `engine` holds one line with `"msg":"engine exited"` and the field `status`
- **AND** the owner's next message is answered

### Requirement: The Claude sign-in hands the owner's terminal back whole
`duq-engine login` with the engine `claude` SHALL stop reading the owner's terminal when the CLI exits, before it returns.
What the owner's terminal sends after the CLI has exited, a terminal's late reply to a query among it, SHALL reach the
terminal's next reader unchanged.

#### Scenario: Pipeline: A late reply of the terminal reaches its next reader
- **GIVEN** a program on the sign-in's pseudo-terminal that queries the terminal (DA1) and exits
- **WHEN** the owner's terminal answers only after the sign-in's pass-through has returned
- **THEN** the next reader of the owner's terminal reads the whole reply

#### Scenario: The prompt after a Claude sign-in holds no terminal reply
- **GIVEN** the engine `claude` signed out
- **WHEN** the install command runs on a terminal over ssh and the owner completes the CLI's sign-in
- **THEN** the command ends with `Duq is installed.`, the check of the token ends without a key press, and the shell
  prompt after it holds nothing the owner did not type

### Requirement: The Claude sign-in checks the token before it keeps it
`duq-engine login` with the engine `claude` SHALL check the token it took by one step of the adapter, inside the
sign-in screen's check, before it keeps it. When its input is not a terminal, the CLI exits without a token on its
screen, the CLI exits with an error, the CLI refuses the token (`authentication_failed`), or the step fails, it
SHALL exit with a non-zero status and the error, keeping nothing. A code the CLI refuses SHALL be the CLI's own to
show and to ask again on its screen.

#### Scenario: Refused token fails the sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq-engine login` runs and the token the CLI showed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the table `secrets` holds no row `engine/claude`

#### Scenario: Pipeline: The Claude sign-in without a terminal fails at once
- **GIVEN** the engine `claude` without a token
- **WHEN** the adapter's sign-in runs with an input that is not a terminal
- **THEN** it fails with `the Claude sign-in needs a terminal`, without starting the CLI

#### Scenario: A refused Claude code stays on the CLI's screen
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner enters a code the CLI does not accept into the CLI's field
- **THEN** the terminal shows the CLI's own refusal, Duq shows nothing of its own until the CLI exits, and the table
  `secrets` holds no row `engine/claude`


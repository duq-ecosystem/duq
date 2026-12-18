## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` on a pseudo-terminal of the owner's terminal's
size, SHALL take the token off the CLI's screen while the CLI runs, the last whole token it shows, and SHALL keep in
the file `credential` of the engine's directory a token its check accepted. The engine SHALL be
signed in while a token is kept. A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL
remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal, the owner opens the link the CLI shows on its own screen and enters
  the code of the page into the CLI's own field
- **THEN** the command ends with `Duq is installed.` without another question, and `duq login --status` exits with 0
- **AND** the file `credential` of the volume `engine-data` holds the token, the table `secrets` holds no row `engine/claude`, and the owner's next message is answered

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the volume `engine-data` holds no file `credential`

#### Scenario: Login on a narrow terminal keeps the whole token
- **GIVEN** the engine `claude` without a token and a terminal narrower than the token
- **WHEN** the install command runs there and the owner completes the CLI's sign-in
- **THEN** the command ends with `Duq is installed.`, and the owner's next message is answered

#### Scenario: Pipeline: The token is read off the screen the CLI leaves
- **GIVEN** a screen 40 columns wide on which the CLI drew an earlier frame and then the token broken into rows
- **WHEN** the adapter reads the token off it
- **THEN** it takes the whole token, and from a screen without a token it takes none

#### Scenario: Pipeline: A token broken inside its prefix is read whole
- **GIVEN** a screen 40 columns wide on which the CLI's text wraps the token inside `sk-ant-oat01-`
- **WHEN** the adapter reads the token off it
- **THEN** it takes the whole token

#### Scenario: Pipeline: A token the CLI clears before it exits is kept
- **GIVEN** the CLI's output in chunks: a frame with the token, then a chunk that clears the screen
- **WHEN** the sign-in passes them through
- **THEN** the token taken is the one the first frame showed

### Requirement: The Claude sign-in checks the token before it keeps it
`duq login` with the engine `claude` SHALL check the token it took by one step of the adapter, inside the
sign-in screen's check, before it keeps it. When its input is not a terminal, the CLI exits without a token on its
screen, the CLI exits with an error, the CLI refuses the token (`authentication_failed`), or the step fails, `duq login`
SHALL exit with a non-zero status and the error, keeping nothing. A code the CLI refuses SHALL be the CLI's own to show
and to ask again on its screen.

#### Scenario: Refused token fails the sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token the CLI showed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the volume `engine-data` holds no file `credential`

#### Scenario: Pipeline: The Claude sign-in without a terminal fails at once
- **GIVEN** the engine `claude` without a token
- **WHEN** the adapter's sign-in runs with an input that is not a terminal
- **THEN** it fails with `the Claude sign-in needs a terminal`, without starting the CLI

#### Scenario: A refused Claude code stays on the CLI's screen
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner enters a code the CLI does not accept into the CLI's field
- **THEN** the terminal shows the CLI's own refusal, Duq shows nothing of its own until the CLI exits, and the volume
  `engine-data` holds no file `credential`

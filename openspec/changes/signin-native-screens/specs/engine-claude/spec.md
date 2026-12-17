## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` on a pseudo-terminal of the owner's terminal's size,
passing the owner's input and the CLI's output through unchanged, SHALL take the token off the screen the CLI leaves
when it exits, and SHALL keep in the database a token its check accepted. The engine SHALL be signed in while a token
is kept. A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal, the owner opens the link the CLI shows on its own screen and enters
  the code of the page into the CLI's own field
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

#### Scenario: Pipeline: The token is read off the screen the CLI leaves
- **GIVEN** a screen 40 columns wide on which the CLI drew an earlier frame and then the token broken into rows
- **WHEN** the adapter reads the token off it
- **THEN** it takes the whole token, and from a screen without a token it takes none

### Requirement: The Claude sign-in checks the token before it keeps it
`duq login` with the engine `claude` SHALL check the token it took by one step of the adapter with it, inside the
sign-in screen's check, before it keeps it. When its input is not a terminal, the CLI exits without a token on its
screen, the CLI exits with an error, the CLI refuses the token (`authentication_failed`), or the step fails, `duq login`
SHALL exit with a non-zero status and the error, keeping nothing. A code the CLI refuses SHALL be the CLI's own to show
and to ask again on its screen.

#### Scenario: Refused token fails the sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token the CLI showed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the table `credentials` holds no token for the engine `claude`

#### Scenario: Pipeline: The Claude sign-in without a terminal fails at once
- **GIVEN** the engine `claude` without a token
- **WHEN** the adapter's sign-in runs with an input that is not a terminal
- **THEN** it fails with `the Claude sign-in needs a terminal`, without starting the CLI

#### Scenario: A refused Claude code stays on the CLI's screen
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner enters a code the CLI does not accept into the CLI's field
- **THEN** the terminal shows the CLI's own refusal, Duq shows nothing of its own until the CLI exits, and the table
  `credentials` holds no token for the engine `claude`

### Requirement: The pipeline checks the sign-in link of the Claude CLI an installation gets
The pipeline SHALL install the Claude CLI with the adapter's installer command at the time of its run, SHALL run the
adapter's sign-in with a pseudo-terminal as the owner's terminal, and SHALL fail when that terminal does not show a
claude.ai authorization link drawn by the CLI. It SHALL then stop the sign-in, complete none, and require that it
fails.

#### Scenario: Pipeline: The installed Claude CLI shows its sign-in on the owner's terminal
- **GIVEN** the Claude CLI installed by the adapter's installer command into a temporary home
- **WHEN** the adapter's sign-in runs with a pseudo-terminal of 50 × 200 as the owner's terminal
- **THEN** that terminal shows a link `https://claude.ai/oauth/authorize?…`, and the sign-in stopped there fails

## REMOVED Requirements

### Requirement: The Claude sign-in link is drawn by Duq
**Reason**: The owner's decision: the Claude sign-in runs on the CLI's own screen; Duq draws no link of it.
**Migration**: `The subscription token is the sign-in of the Claude engine`: the CLI shows its link on the owner's
terminal.

### Requirement: The Claude sign-in asks for the code in Duq's field
**Reason**: The owner types the code into the CLI's own field; Duq asks nothing and types nothing into the CLI.
**Migration**: `The subscription token is the sign-in of the Claude engine`.

### Requirement: Ctrl-C ends the Claude sign-in
**Reason**: On the CLI's own screen the keys, Ctrl-C among them, are the CLI's. A CLI that ends without a token ends
`duq login` with its error.
**Migration**: `The Claude sign-in checks the token before it keeps it`.

### Requirement: The Claude sign-in stops when the CLI's output is not what Duq expects
**Reason**: Duq no longer waits for a link or an outcome on the CLI's screen; it waits for the CLI to exit.
**Migration**: None.

### Requirement: The Claude sign-in's time limits are configured
**Reason**: The limits lost their only user. `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` and `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT` are
removed.
**Migration**: `The sign-in has no time limits` of `signin-native-screens`.

### Requirement: The owner's code is awaited without a limit
**Reason**: No part of the sign-in has a limit any more, so this exception is void.
**Migration**: `The sign-in has no time limits` of `signin-native-screens`.

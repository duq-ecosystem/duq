## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` with the owner's terminal as its standard
streams and SHALL read nothing of what the CLI shows. After the CLI has exited with 0, it SHALL ask
`Token the Claude CLI printed above` in Duq's sign-in field and SHALL keep in the file `credential` of the engine's
directory, and nowhere else, a token its check accepted. The engine SHALL be signed in while a token is kept. A step
the CLI refuses for its token SHALL fail with the signed-out error and SHALL remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal, the owner opens the link the CLI shows on its own screen, enters
  the code of the page into the CLI's own field, and pastes the token the CLI printed into Duq's field
  `Token the Claude CLI printed above`
- **THEN** the command ends with `Duq is installed.` without another question, and `duq login --status` exits with 0
- **AND** the file `credential` of the volume `engine-data` holds the token, the table `secrets` holds no row
  `engine/claude`, `.env` holds no `CLAUDE_CODE_OAUTH_TOKEN`, and the owner's next message is answered

#### Scenario: Login on a terminal resized during the sign-in keeps the token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs over `ssh -t` in a window that is maximised after the command has started, and
  the owner completes the CLI's sign-in and pastes its token into Duq's field
- **THEN** the command ends with `Duq is installed.`, and the owner's next message is answered

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the volume `engine-data` holds no file `credential`

#### Scenario: Pipeline: The token question keeps a token the CLI accepts
- **GIVEN** the engine `claude` without a token and a CLI that answers a step with the token
- **WHEN** the adapter's attempt is answered with the token
- **THEN** it asked `Token the Claude CLI printed above`, made one step of the CLI with `CLAUDE_CODE_OAUTH_TOKEN` set
  to the token inside the dialogue's check, and keeps the token

### Requirement: The Claude sign-in checks the token before it keeps it
`duq login` with the engine `claude` SHALL check the token it was given by one step of the adapter, inside the
sign-in screen's check, before it keeps it. A token the CLI refuses (`authentication_failed`) SHALL be shown with
`the Claude CLI refused the token` and asked again (`signin-retry`), without running the CLI's sign-in again. When
its input is not a terminal, the CLI exits with an error, or the step fails otherwise, `duq login` SHALL exit with a
non-zero status and the error, keeping nothing; an exit of the CLI that is not 0 SHALL be
`duq: the Claude sign-in failed: <exit>`, under the CLI's own text. A code the CLI refuses SHALL be the CLI's own to
show and to ask again on its screen.

#### Scenario: A refused token is asked again
- **GIVEN** the install command on a terminal with the engine `claude` signed out, after the CLI's sign-in
- **WHEN** the owner pastes a token the CLI refuses into Duq's field
- **THEN** the terminal shows `✗ the Claude CLI refused the token` and the field again, no screen of the CLI, and
  the install command goes on once the token the CLI printed is pasted

#### Scenario: Pipeline: A refused token is shown and asked again without the CLI's sign-in
- **GIVEN** the engine `claude` without a token and a CLI that refuses the first token with `authentication_failed`
  and accepts the second
- **WHEN** `duq login`'s attempts run the adapter's attempt
- **THEN** the first attempt ends with a refusal `the Claude CLI refused the token` and keeps nothing, and the second
  keeps the second token

#### Scenario: An abandoned Claude sign-in keeps nothing
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner presses Ctrl-C at the CLI's field of the code, or at Duq's field of the token
- **THEN** the command ends with the status 130 and `duq: interrupted`, and the volume `engine-data` holds no file
  `credential`

#### Scenario: Pipeline: The Claude sign-in without a terminal fails at once
- **GIVEN** the engine `claude` without a token
- **WHEN** the adapter's sign-in runs with an input that is not a terminal
- **THEN** it fails with `the Claude sign-in needs a terminal`, without starting the CLI

#### Scenario: A refused Claude code stays on the CLI's screen
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner enters a code the CLI does not accept into the CLI's field
- **THEN** the terminal shows the CLI's own refusal, Duq shows nothing of its own until the CLI exits, and the volume
  `engine-data` holds no file `credential`

## REMOVED Requirements

### Requirement: The Claude sign-in hands the owner's terminal back whole
**Reason**: Duq no longer reads the owner's terminal while the CLI runs: the CLI is given the terminal as its
standard streams, and nothing of Duq's copies what the owner types.
**Migration**: none; the terminal is the CLI's while it runs and Duq's field's after it.

### Requirement: The Claude sign-in shows no token
**Reason**: hiding the token needed a copy of the CLI's screen in Duq's memory, which held nothing on a terminal of
the size 0 × 0 and let the token through while Duq read none. The CLI prints the token on its own screen, as its
documentation says, and the owner pastes it into Duq's field.
**Migration**: `The subscription token is the sign-in of the Claude engine` keeps the token in its one file.

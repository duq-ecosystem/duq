## ADDED Requirements

### Requirement: The Claude CLI signs in on the owner's terminal
`duq login` with the engine `claude` SHALL run `claude setup-token` once, with the owner's terminal as its standard
streams, and SHALL read nothing of what the CLI shows. It SHALL refuse an input that is not a terminal without
starting the CLI. An exit of the CLI that is not 0 SHALL end `duq login` with the status 1 and
`duq: the Claude sign-in failed: <exit>`, under the CLI's own text, keeping nothing.

#### Scenario: Pipeline: The Claude sign-in without a terminal fails at once
- **GIVEN** the engine `claude` without a token
- **WHEN** the adapter's sign-in runs with an input that is not a terminal
- **THEN** it fails with `the Claude sign-in needs a terminal`, without starting the CLI

#### Scenario: A refused Claude code stays on the CLI's screen
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner enters a code the CLI does not accept into the CLI's field
- **THEN** the terminal shows the CLI's own refusal, Duq shows nothing of its own until the CLI exits, and the volume
  `engine-data` holds no file `credential`

#### Scenario: Login on a terminal resized during the sign-in keeps the token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs over `ssh -t` in a window that is maximised after the command has started, and
  the owner completes the CLI's sign-in and pastes its token into Duq's field
- **THEN** the command ends with `Duq is installed.`, and the owner's next message is answered

### Requirement: The Claude token is asked in Duq's field
After the CLI's sign-in has exited with 0, `duq login` with the engine `claude` SHALL ask
`Token the Claude CLI printed above` in Duq's sign-in field, SHALL check the answer by one step of the CLI with it
inside the field's check, and SHALL keep a token the check accepted in the file `credential` of the engine's
directory and nowhere else. The engine SHALL be signed in while a token is kept.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal, the owner opens the link the CLI shows on its own screen, enters
  the code of the page into the CLI's own field, and pastes the token the CLI printed into Duq's field
  `Token the Claude CLI printed above`
- **THEN** the command ends with `Duq is installed.` without another question, and `duq login --status` exits with 0
- **AND** the file `credential` of the volume `engine-data` holds the token, the table `secrets` holds no row
  `engine/claude`, `.env` holds no `CLAUDE_CODE_OAUTH_TOKEN`, and the owner's next message is answered

#### Scenario: Pipeline: The token question keeps a token the CLI accepts
- **GIVEN** the engine `claude` without a token and a CLI that answers a step with the token
- **WHEN** the adapter's attempt is answered with the token
- **THEN** it asked `Token the Claude CLI printed above`, made one step of the CLI with `CLAUDE_CODE_OAUTH_TOKEN` set
  to the token inside the dialogue's check, and keeps the token

#### Scenario: An abandoned Claude sign-in keeps nothing
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner presses Ctrl-C at the CLI's field of the code, or at Duq's field of the token
- **THEN** the command ends with the status 130 and `duq: interrupted`, and the volume `engine-data` holds no file
  `credential`

### Requirement: A refused Claude token is asked again
A token the CLI refuses in the check (`authentication_failed`) SHALL end the attempt with the refusal
`the Claude CLI refused the token`, keeping nothing, and SHALL be asked again (`signin-retry`) without running the
CLI's sign-in again. Any other failure of the check SHALL end `duq login` with the status 1 and the error.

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

### Requirement: A token the CLI refuses in a step signs the Claude engine out
A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL remove the token.

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the volume `engine-data` holds no file `credential`

## REMOVED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
**Reason**: it took the token off a copy of the CLI's screen in Duq's memory, sized by the owner's terminal at the
start; on a terminal of the size 0 × 0, which `docker compose run` gives a program at its start, the copy held no
token.
**Migration**: `The Claude CLI signs in on the owner's terminal`, `The Claude token is asked in Duq's field` and
`A token the CLI refuses in a step signs the Claude engine out`.

### Requirement: The Claude sign-in checks the token before it keeps it
**Reason**: a refused token ended the sign-in; it is now asked again in Duq's field.
**Migration**: `The Claude CLI signs in on the owner's terminal`, `The Claude token is asked in Duq's field` and
`A refused Claude token is asked again`.

### Requirement: The Claude sign-in hands the owner's terminal back whole
**Reason**: Duq no longer reads the owner's terminal while the CLI runs: the CLI is given the terminal as its
standard streams, and nothing of Duq's copies what the owner types.
**Migration**: none; the terminal is the CLI's while it runs and Duq's field's after it.

### Requirement: The Claude sign-in shows no token
**Reason**: hiding the token needed the copy of the CLI's screen, which held nothing on a terminal of the size 0 × 0
and let the token through while Duq read none. The CLI prints the token on its own screen, as its documentation says,
and the owner pastes it into Duq's field.
**Migration**: `The Claude token is asked in Duq's field` keeps the token in its one file.

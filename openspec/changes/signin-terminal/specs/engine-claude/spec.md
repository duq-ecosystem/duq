## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` on a pseudo-terminal the owner does not see, show
its link on Duq's screen, type the code the owner pastes into Duq's field, and keep in the database the token the CLI
then shows once its check accepted it. The engine SHALL be signed in while a token is kept. A step the CLI refuses for
its token SHALL fail with the signed-out error and SHALL remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal and the owner opens the link Duq shows and pastes the code of the page
- **THEN** the command ends with `Duq is installed.` without another question, and `duq login --status` exits with 0
- **AND** the table `credentials` holds the token for the engine `claude`, and the owner's next message is answered

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the table `credentials` holds nothing for the engine `claude`

#### Scenario: Login on a narrow terminal keeps the whole token
- **GIVEN** the engine `claude` without a token and a terminal narrower than the token
- **WHEN** the install command runs there and the owner completes the sign-in
- **THEN** the whole token is kept, read off the CLI's screen of the adapter's fixed size, and the command ends with
  `Duq is installed.`

## REMOVED Requirements

### Requirement: The Claude sign-in checks the token
**Reason**: The sign-in no longer needs a terminal of its own, so its scenario of a missing terminal no longer holds.
**Migration**: `The Claude sign-in checks the token before it keeps it` below.

## ADDED Requirements

### Requirement: The Claude sign-in checks the token before it keeps it
`duq login` with the engine `claude` SHALL check the token it took by one step of the adapter with it before it keeps
it. When the CLI shows no link, refuses the code, shows no token, refuses the token (`authentication_failed`), or the
step fails, `duq login` SHALL exit with a non-zero status and the error, keeping nothing. A refused code SHALL be named
`the Claude CLI refused the code: <text>`. The sign-in SHALL need no terminal of its own.

#### Scenario: Refused token fails the sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token the CLI showed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the table `credentials` holds no token for the engine `claude`

#### Scenario: A refused code ends the sign-in with the CLI's text
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner pastes a code the CLI does not accept
- **THEN** the command shows `duq: the Claude CLI refused the code: That code wasn't accepted.` followed by the rest of
  the CLI's text, and the table `credentials` holds no token for the engine `claude`

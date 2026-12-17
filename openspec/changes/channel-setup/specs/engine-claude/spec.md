## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
The sign-in of the engine `claude` SHALL run `claude setup-token` on a pseudo-terminal the owner does not see, SHALL
show its link in the sign-in dialogue, SHALL give it the code the owner sends there, SHALL take the token the CLI then
shows, and SHALL keep in the database a token that its check accepted. It SHALL ask the owner nothing but the code. The
engine SHALL be signed in while a token is kept. A step the CLI refuses for its token SHALL fail with the signed-out
error and SHALL remove it.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** the owner opens the link of the dialogue and sends the code of the page
- **THEN** `duq login --status` exits with 0
- **AND** the table `credentials` holds the token for the engine `claude`, and the owner's next message is answered

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out.`, followed by a new link
- **AND** the table `credentials` held nothing for the engine `claude` before the owner signed in again

#### Scenario: Login on a narrow terminal keeps the whole token
- **GIVEN** the engine `claude` without a token
- **WHEN** the owner completes the sign-in in the dialogue
- **THEN** the whole token is kept, read off the CLI's screen of the adapter's fixed size, and the owner's next message
  is answered

## REMOVED Requirements

### Requirement: The Claude sign-in checks the token
**Reason**: The sign-in no longer needs a terminal, so its scenario of a missing terminal no longer holds.
**Migration**: `The Claude sign-in checks the token before it keeps it` below.

## ADDED Requirements

### Requirement: The Claude sign-in checks the token before it keeps it
The sign-in of the engine `claude` SHALL check the token it took by one step of the adapter with it before it keeps
it. When the CLI shows no link, refuses the code, shows no token, refuses the token (`authentication_failed`), or the
step fails, the attempt SHALL fail with the error, keeping nothing. A refused code SHALL be named
`the Claude CLI refused the code: <text>`, with the text the CLI gives for it. The sign-in SHALL need no terminal.

#### Scenario: Refused token fails the attempt
- **GIVEN** the engine `claude` without a token
- **WHEN** the token the CLI showed is one the CLI refuses
- **THEN** the attempt fails, and the table `credentials` holds no token for the engine `claude`

#### Scenario: A refused code ends the attempt with the CLI's text
- **GIVEN** the engine `claude` without a token
- **WHEN** the owner sends a code the CLI does not accept
- **THEN** the owner receives `The sign-in failed: the Claude CLI refused the code: That code wasn't accepted.`
  followed by the rest of the CLI's text, and the table `credentials` holds no token for the engine `claude`

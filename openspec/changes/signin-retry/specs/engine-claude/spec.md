## MODIFIED Requirements

### Requirement: The Claude sign-in checks the token before it keeps it
`duq login` with the engine `claude` SHALL check the token it took by one step of the adapter with it before it keeps
it. When the CLI shows no link, shows no token, refuses the token (`authentication_failed`), or the step fails,
`duq login` SHALL exit with a non-zero status and the error, keeping nothing. A refused code SHALL end the attempt with
the refusal `the Claude CLI refused the code: <text>`, keeping nothing, and a new attempt SHALL start. The sign-in SHALL need no terminal of its own.

#### Scenario: Refused token fails the sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token the CLI showed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the table `credentials` holds no token for the engine `claude`

#### Scenario: A refused code ends the sign-in with the CLI's text
- **GIVEN** the install command on a terminal with the engine `claude` signed out
- **WHEN** the owner pastes a code the CLI does not accept
- **THEN** the terminal shows `✗ the Claude CLI refused the code: That code wasn't accepted.` followed by the rest of
  the CLI's text and a new link, and the table `credentials` holds no token for the engine `claude`

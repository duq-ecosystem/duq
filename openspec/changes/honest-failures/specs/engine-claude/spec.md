## ADDED Requirements

### Requirement: The Claude sign-in checks the token
`duq login` with the engine `claude` SHALL check a pasted token by one step of the adapter with it before it keeps it.
For a token the CLI refuses (`authentication_failed`) it SHALL print `Claude refused this token.` and ask again; any
other failure of the step SHALL end `duq login` with a non-zero status and that error, keeping nothing.

#### Scenario: Refused token is asked again at sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and a token the CLI refuses is entered, then the token that `claude setup-token` printed
- **THEN** it has printed `Claude refused this token.` once and exits with 0
- **AND** the table `credentials` holds the second token for the engine `claude`

## MODIFIED Requirements

### Requirement: The subscription token is the sign-in of the Claude engine
`duq login` with the engine `claude` SHALL run `claude setup-token` on its terminal, SHALL then ask for the token it
printed, and SHALL keep in the database a token that its check accepted. The engine SHALL be signed in while a token
is kept. A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL remove the token.

#### Scenario: Login keeps the subscription token
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token that `claude setup-token` printed is entered after the CLI's own sign-in
- **THEN** it exits with 0, the CLI's `setup-token` has run once, and `duq login --status` exits with 0
- **AND** the table `credentials` holds the token for the engine `claude`

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 1, and the table `credentials` holds nothing for the engine `claude`

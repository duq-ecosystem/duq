## MODIFIED Requirements

### Requirement: The Claude sign-in checks the token
`duq login` with the engine `claude` SHALL run `claude setup-token` on the owner's terminal, take the token the CLI
prints, check it by one step of the adapter with it, and keep it. It SHALL ask the owner nothing beyond what the CLI
asks. When the CLI prints no token, refuses the token (`authentication_failed`), or the step fails, `duq login` SHALL
exit with a non-zero status and the error, keeping nothing.

#### Scenario: Refused token is asked again at sign-in
- **GIVEN** the engine `claude` without a token
- **WHEN** `duq login` runs and the token the CLI printed is one the CLI refuses
- **THEN** it exits with a non-zero status, and the table `credentials` holds no token for the engine `claude`

#### Scenario: Sign-in asks for nothing after the browser step
- **GIVEN** the engine `claude` without a token
- **WHEN** the install command runs on a terminal and the owner authorises the CLI in the browser and enters the code
  the CLI asks for
- **THEN** the command ends with `Duq is installed.` without another question
- **AND** the table `credentials` holds the token for the engine `claude`, and the owner's next message is answered

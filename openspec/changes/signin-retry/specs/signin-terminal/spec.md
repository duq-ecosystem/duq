## MODIFIED Requirements

### Requirement: The engine is signed in on the installer's terminal
`duq login` SHALL run the sign-in of the configured engine on its terminal, through Duq's screen of a sign-in, for
every engine: the engine's link, if it has one, and each value the sign-in asks for. A refused attempt SHALL be followed
by a new one, as `A refused attempt is shown and a new one starts` of `signin-retry` says; any other failure SHALL end
it with the status 1 and `duq: <error>`; Ctrl-C SHALL end it with the status 130 and `duq: interrupted`. The core SHALL
NOT sign its engine in.

#### Scenario: The owner signs the Claude engine in on the terminal
- **GIVEN** the install command run over SSH on a terminal, with the engine `claude` signed out
- **WHEN** the sign-in step comes, the owner opens the link Duq shows and pastes the code of the page into the field
- **THEN** the command ends with `Duq is installed.`, and the owner receives the greeting of the version in Telegram

#### Scenario: The owner signs the Antigravity engine in on the terminal
- **GIVEN** the install command run over SSH on a terminal, with the engine `antigravity` signed out
- **WHEN** the sign-in step comes, the owner opens the link Duq shows and pastes the authorization code into the field
- **THEN** the command ends with `Duq is installed.`, and the owner's next message in Telegram is answered

#### Scenario: A refused key ends the install command
- **GIVEN** the install command on a terminal with the engine `native` signed out
- **WHEN** the owner types a key the provider refuses into the field `API key of the model provider`
- **THEN** the terminal shows `✗ the provider refused this key` and the field again, and the install command goes on
  once a key the provider accepts is typed

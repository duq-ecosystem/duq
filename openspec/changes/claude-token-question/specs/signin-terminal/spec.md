## MODIFIED Requirements

### Requirement: The engine is signed in on the installer's terminal
`duq login` SHALL run the sign-in of the configured engine on its terminal: the runtime's own sign-in on its own
screen for `antigravity` and `claude` (`signin-native-screens`), then Duq's question of the token for `claude` and of
the key for `native`. A refused key or token SHALL be asked again (`signin-retry`); any other failure SHALL end it
with the status 1 and `duq: <error>`; Ctrl-C at Duq's question, with 130 and `duq: interrupted`. The core SHALL NOT
sign its engine in.

#### Scenario: A refused key ends the install command
- **GIVEN** the install command on a terminal with the engine `native` signed out
- **WHEN** the owner types a key the provider refuses into the field `API key of the model provider`
- **THEN** the terminal shows `✗ the provider refused this key` and the field again, and the install command goes on
  once a key the provider accepts is typed

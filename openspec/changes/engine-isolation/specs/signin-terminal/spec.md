## MODIFIED Requirements

### Requirement: The engine is signed in on the installer's terminal
The engine's sign-in command SHALL run the sign-in on its terminal: `duq-engine login` for `claude` and
`antigravity`, the runtime's own sign-in on its own screen (`signin-native-screens`); `duq-gateway login` for
`native`, its key question on Duq's sign-in screen. A refused key SHALL be asked again (`signin-retry`); any other
failure SHALL end it with the status 1 and `<program>: <error>`; Ctrl-C at Duq's question SHALL end it with the
status 130 and `<program>: interrupted`.

#### Scenario: A refused key ends the install command
- **GIVEN** the install command on a terminal with the engine `native` signed out
- **WHEN** the owner types a key the provider refuses into the field `API key of the model provider`
- **THEN** the terminal shows `✗ the provider refused this key` and the field again, and the install command goes on
  once a key the provider accepts is typed


## MODIFIED Requirements

### Requirement: The configuration of signin-native-screens
`duq login` for an engine with a runtime SHALL read `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR`,
`DUQ_ENGINE_TIMEOUT` and `PATH`, as `engine-isolation` states them, and no other variable; a runtime that cannot be
started SHALL be told as `duq: DUQ_ENGINE_COMMAND: <error>`. The size of the pseudo-terminal is the owner's
terminal's, no variable.

#### Scenario: Pipeline: The sign-in of a runtime names the variable of a missing executable
- **WHEN** `duq login --accepted` runs with `DUQ_ENGINE=antigravity` and a `DUQ_ENGINE_COMMAND` that does not exist
- **THEN** it exits with 2 and one error line that begins with `duq: DUQ_ENGINE_COMMAND:`

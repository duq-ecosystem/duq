## MODIFIED Requirements

### Requirement: Taken ends the step of the bridge
`Taken` SHALL end the step and return its parts. An error the step's provider returns for a call SHALL be given at
once to the function the step was offered with, which fails the step, and SHALL be the error of that call to the
runtime; the failed call leaves no part.

#### Scenario: Pipeline: A tool called outside a step is refused
- **GIVEN** a bridge whose step was taken
- **WHEN** the runtime calls a tool of that step
- **THEN** the call fails with `no active step`, and the provider is not called

#### Scenario: Pipeline: A tool that fails in the core fails its step at once
- **GIVEN** a bridge that offers a step the tool `boom`, whose provider returns the error `E` for it
- **WHEN** the runtime calls `boom`
- **THEN** the function the step was offered with is called with `E` before the call returns, the call returns an
  error to the runtime, and `Taken` returns no part

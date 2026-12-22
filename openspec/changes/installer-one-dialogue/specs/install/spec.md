## MODIFIED Requirements

### Requirement: The port Screen of the installer asks and steps

`internal/install` SHALL declare `Screen`, one interface: `Header`, `Choose`, `Ask`, `Step` and `Done`. A question
interrupted by Ctrl-C SHALL return `ErrInterrupted`; one of a plain screen whose input ended, `ErrNoAnswer`. A
problem a check returns SHALL ask again with the problem shown; an error of a check ends the question with it.
`Step` SHALL return its work's error, and after a cancelled context the context's error once the work has returned.

#### Scenario: Pipeline: A question whose check fails ends with its check's error
- **GIVEN** the plain screen and the styled screen
- **WHEN** a question is answered and its check returns an error
- **THEN** the question returns that error and is not asked again

#### Scenario: Pipeline: The installer writes nothing past its screen
- **WHEN** an installer on a screen in memory runs to its end
- **THEN** every line it showed went through the screen, and it wrote nothing to a stream of its own

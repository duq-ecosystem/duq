## MODIFIED Requirements

### Requirement: The table of commands is the one place of an interrupt
The table of the commands of `duq` SHALL mark the commands that wait for the owner: `login`, `install`, `pair`,
`credential`, `node`, `deploy` and `switch`. A marked command that fails after `SIGINT` or `SIGTERM` arrived, or
with the error of a program that `SIGINT` ended or that exited with the status 130, SHALL end as an interrupt,
whatever step failed, and the table SHALL be the one place that makes it so. `healthcheck` and `engine` SHALL end with their own error.

#### Scenario: Pipeline: A command that waits for the owner and fails after a signal ends as an interrupt
- **GIVEN** a context that has ended, as after `SIGINT` or `SIGTERM`, and no variable of Duq
- **WHEN** each of `login`, `install`, `pair`, `credential`, `node`, `deploy`, `switch`, `healthcheck` and `engine`,
  and `switch` to an engine that is none from an install directory,
  is run in it
- **THEN** the first seven and that `switch` end with the interrupt's error, and `healthcheck` and `engine` end with their own error

#### Scenario: Pipeline: A command whose program the owner stopped ends as an interrupt
- **GIVEN** no signal, and a command of the table that waits for the owner
- **WHEN** it fails with an error that wraps the end of a program: by the exit status 130, by `SIGINT`, by the exit
  status 1, and by `SIGKILL`
- **THEN** the first two end with the interrupt's error, and the last two with their own error

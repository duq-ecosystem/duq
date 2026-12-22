## ADDED Requirements

### Requirement: The installer's input is read by its questions and its dialogues alone

A program that `duq install`, `duq switch` or `duq deploy` starts SHALL be given an empty standard input, but two: a
dialogue in a container (`duq pair`, `duq login`), which is given the installer's own, and a command of `InCore`,
which is given its text. No other command of Docker or Docker Compose, no installer of a runtime, no
`duq-node install` and no `duq install` of a deployment SHALL read what the owner types or pipes to the installer.

#### Scenario: Pipeline: A command of the stack reads nothing of the installer's input
- **GIVEN** a stack on the real Docker Compose whose installer's input holds a Compose file
- **WHEN** the stack is asked for `--file - config`, a command of Docker Compose that reads its Compose file from the
  standard input
- **THEN** the command fails with `empty compose file`

#### Scenario: Pipeline: A deployment whose programs read no input deploys its commit
- **GIVEN** the production installation
- **WHEN** the merge queue pushes the commit `H` of this change to `master`
- **THEN** the step `Deploy` of the job `release` is green, and `GET /health` reports `H`

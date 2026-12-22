## ADDED Requirements

### Requirement: A case is tested once

A case that a row of a table test runs SHALL NOT be run again by a test of its own. A scenario whose case is a row
SHALL have its title as the name of the row or as a comment beside it, so that every scenario still names its test.

#### Scenario: Pipeline: The cases of a step's two ends and of a pasted token are rows

- **WHEN** the unit tests of `internal/engine/step` and `internal/engine/claude` run
- **THEN** the rows named by the scenarios of a step whose caller is gone and of a step that outlasts its time limit
  pass, each with the error of its end, without the error of the other and with the error of its stop, and the row
  of a token broken by white space keeps the whole token and starts the CLI once

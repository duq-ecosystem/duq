## ADDED Requirements

### Requirement: A test shows a behaviour of this repository's code

A test SHALL fail only when a behaviour of this repository's code is broken. The repository SHALL hold no test that
compares a constant or an embedded file with a copy typed into the test, tests a test double, tests a library, a
vendor's program, Compose or Postgres itself, reads or renders the deployment files, or shows what another test
already shows.

#### Scenario: Pipeline: The suites pass without the tests that showed nothing

- **WHEN** the pipeline runs the linter, the unit tests and the integration tests after the deletion
- **THEN** all pass, and `test/compose` holds only the tests of the installer

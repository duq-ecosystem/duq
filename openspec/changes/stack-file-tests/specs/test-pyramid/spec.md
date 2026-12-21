## ADDED Requirements

### Requirement: The files of the stack have no test of their text

No test of this repository SHALL parse or read `deploy/compose.yaml`, `deploy/.env.example` or `scripts/install.sh`
to compare their text. What they do SHALL be verified on the real Docker Compose by `test/compose` and on the
production installation.

#### Scenario: Pipeline: The package deploy has no test

- **WHEN** the pipeline runs the tests
- **THEN** the package `deploy` has no test file, and the run is green

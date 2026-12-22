## ADDED Requirements

### Requirement: The core's database is opened for a sign-in kept in the store alone

A command of `duq` that builds the configured engine for its sign-in SHALL open the core's database when that
engine's sign-in is kept in the store of secrets, and SHALL NOT open it for any other engine. Whether a sign-in is
kept in the store SHALL be answered by one function, which the place that decides where a sign-in is kept reads too.

#### Scenario: Pipeline: The status of a runtime's sign-in opens no database

- **GIVEN** an engine with a runtime that keeps its sign-in, an empty engine's directory, and no variable of the
  database
- **WHEN** `duq login --status` is run
- **THEN** it exits with 3, prints nothing, and opens nothing outside its process

#### Scenario: Pipeline: The status of a sign-in kept in the store reads the store

- **GIVEN** an engine without a runtime that keeps its sign-in, a file `credential` in the engine's directory, and
  an empty store of secrets
- **WHEN** `duq login --status` is run
- **THEN** it exits with 3 and prints nothing

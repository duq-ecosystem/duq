## MODIFIED Requirements

### Requirement: What version-greeting stores
The capability SHALL store one `input.received` of the kind `version` per greeted version, a row of the table
`events` that `telegram-text-turn` states, with the origin `version:<version>`. A start on a version that has such
a row SHALL ask the journal for no append; the latest such row is the last greeted version. It has no table of its
own, and it reads and never writes `owner.greeted`. It keeps no secret.

#### Scenario: Pipeline: The last greeted version is read from the journal after a restart
- **GIVEN** an agent of the version `1.2.0.0` with notes of `1.1.0.0` and `1.2.0.0`, whose journal holds the
  `input.received` with the origin `version:1.1.0.0`
- **WHEN** it starts and runs
- **THEN** `Version.Notes` is called with `1.1.0.0`

#### Scenario: Pipeline: A start on a greeted version asks the journal for nothing
- **GIVEN** an agent of the version `1.2.3.4` whose journal holds the `input.received` with the origin
  `version:1.2.3.4` and, after it, one with the origin `version:9.9.9.9`
- **WHEN** it starts and runs
- **THEN** the journal is asked for no append, and `Version.Notes` is not called

#### Scenario: A restart leaves no gap in the journal
- **GIVEN** the production installation that has greeted its owner on its version
- **WHEN** the core's container is restarted, the owner sends `hello`, and the table `events` is read with `psql`
- **THEN** the `seq` of the `input.received` of `hello` follows the last `seq` before the restart

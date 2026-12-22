## MODIFIED Requirements

### Requirement: Pairing status tells whether an owner exists
`duq pair --status` SHALL exit with 0 when an owner exists, with 3 and no output when none exists, and with 2 and one
line `duq: <error>` on standard error when it cannot tell. It SHALL open the store as the core does at its start,
the migrations applied. A status that fails after `SIGINT` or `SIGTERM` arrived SHALL end as an interruption: the
exit status 130 and the line `duq: interrupted`.

#### Scenario: Pipeline: Pairing status without an owner
- **GIVEN** a database without an owner
- **WHEN** `duq pair --status` runs
- **THEN** it exits with 3 and prints nothing

#### Scenario: Pipeline: Pairing status on a database nothing has prepared
- **GIVEN** a database whose identity fails until the migrations are applied
- **WHEN** `duq pair --status` runs
- **THEN** it exits with 3 and prints nothing

#### Scenario: Pipeline: Pairing status reports an error
- **GIVEN** `DUQ_POSTGRES_DSN` pointing to a closed port
- **WHEN** `duq pair --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq: ` and contains `DUQ_POSTGRES_DSN`

#### Scenario: Pipeline: An interrupted pairing status ends as an interruption
- **GIVEN** the built program `duq` and a database address whose listener accepts the connection and answers nothing
- **WHEN** `duq pair --status` runs and receives `SIGINT` once it has connected
- **THEN** it exits with 130 and standard error is `duq: interrupted`

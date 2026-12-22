## MODIFIED Requirements

### Requirement: The credential is kept by a command
`duq credential` SHALL read the credential from standard input to its end, cut one trailing line break, and keep
it; an empty value SHALL be refused with `duq: the credential is empty` and the exit code 1. `duq credential --status`
SHALL exit with 0 when the credential is kept and the platform accepts it, with 3 and no output when none is kept or
the platform refuses it, and with 2 and one line `duq: <error>` when it cannot tell. Neither SHALL print a secret.

#### Scenario: Pipeline: Credential status and keeping
- **GIVEN** a store without a credential, and a channel whose check accepts `abc`
- **WHEN** `duq credential --status` runs, then `duq credential` with `abc` and a line break on standard input, then
  the status again
- **THEN** the statuses are 3 with no output, then 0, and the store holds `abc` under the default channel's name

#### Scenario: Pipeline: A kept credential the platform refuses is asked again
- **GIVEN** a store with a credential that the channel's check refuses
- **WHEN** `duq credential --status` runs
- **THEN** it exits with 3 and prints nothing

#### Scenario: Pipeline: Empty credential is refused
- **WHEN** `duq credential` runs with an empty standard input
- **THEN** it exits with 1 and standard error is `duq: the credential is empty`, and the store holds nothing

#### Scenario: Pipeline: Credential status of a store that fails
- **GIVEN** a store whose reads fail
- **WHEN** `duq credential --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq: `

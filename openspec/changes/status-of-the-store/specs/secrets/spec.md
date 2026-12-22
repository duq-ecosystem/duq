## MODIFIED Requirements

### Requirement: The credential is kept by a command
`duq credential` SHALL read the credential from standard input to its end, cut one trailing line break, and keep
it; an empty value SHALL be refused with `duq: the credential is empty` and the exit code 1. `duq credential --status`
SHALL exit with 0 when a credential is kept and with 3 and no output when none is, asking no platform, and with 2 and
one line `duq: <error>` when it cannot tell. Neither SHALL print a secret.

#### Scenario: Pipeline: Credential status and keeping
- **GIVEN** a store without a credential
- **WHEN** `duq credential --status` runs, then `duq credential` with `abc` and a line break on standard input, then
  the status again
- **THEN** the statuses are 3 with no output, then 0, and the store holds `abc` under the default channel's name

#### Scenario: Pipeline: The status of a kept credential asks no platform
- **GIVEN** a store with a credential, and a channel whose check refuses it
- **WHEN** `duq credential --status` runs
- **THEN** it exits with 0 and prints nothing, and the channel's check was not called

#### Scenario: Pipeline: A kept credential the platform refuses is asked again
- **GIVEN** a store with a credential that the channel's check refuses
- **WHEN** `duq credential --accepted` runs
- **THEN** it exits with 3 and prints nothing

#### Scenario: Pipeline: Empty credential is refused
- **WHEN** `duq credential` runs with an empty standard input
- **THEN** it exits with 1 and standard error is `duq: the credential is empty`, and the store holds nothing

#### Scenario: Pipeline: Credential status of a store that fails
- **GIVEN** a store whose reads fail
- **WHEN** `duq credential --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq: `

## ADDED Requirements

### Requirement: The platform is asked about the kept credential by a flag of its own
`duq credential --accepted` SHALL exit with 0 when a credential is kept and the channel's check with its platform
accepts it, with 3 and no output when none is kept or the platform refuses it, and with 2 and one line `duq: <error>`
when it cannot tell, a platform that does not answer included. No other command of the core but the core itself at
its start SHALL ask the platform about a kept credential.

#### Scenario: Pipeline: The platform accepts only a kept credential
- **GIVEN** a channel whose check accepts `abc`, and a store with no credential, and then with `abc`
- **WHEN** `duq credential --accepted` runs for each
- **THEN** it exits with 3 and with 0, and prints nothing

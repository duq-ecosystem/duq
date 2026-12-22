## MODIFIED Requirements

### Requirement: The command duq login
`duq login` SHALL run the sign-in of the adapter named by `DUQ_ENGINE` and exit with 0, with 130 on an interruption
and with 1 on any other error. `duq login --status` SHALL exit with 0 when the adapter's `SignedIn` reports true,
with 3 when false, and with 2 on an error. It SHALL keep what the sign-in obtains where `cmd/duq` decides in one
place: the file for an adapter with a runtime, the store of secrets otherwise.

#### Scenario: Pipeline: An error of the status check exits with 2
- **WHEN** `duq login --status` runs with `DUQ_ENGINE=native`, its address and its time limit, and no
  `DUQ_POSTGRES_DSN`
- **THEN** it exits with 2 and one error line naming `DUQ_POSTGRES_DSN`

#### Scenario: Pipeline: A signed-out engine answers its status with 3
- **GIVEN** an engine adapter whose `SignedIn` reports false
- **WHEN** `duq login --status` is called through the program's function
- **THEN** it returns 3 and has written nothing

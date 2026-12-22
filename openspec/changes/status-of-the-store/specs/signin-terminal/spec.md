## MODIFIED Requirements

### Requirement: The command duq login
`duq login` SHALL run the sign-in of the adapter named by `DUQ_ENGINE` and exit with 0, with 130 on an interruption
and with 1 on any other error. `duq login --status` SHALL exit with 0 when the adapter's sign-in is kept, with 3 when
it is not, and with 2 on an error; it SHALL ask neither a runtime nor a provider. It SHALL keep what the sign-in
obtains where `cmd/duq` decides in one place: the file for an adapter with a runtime, the store of secrets otherwise.

#### Scenario: Pipeline: An error of the status check exits with 2
- **WHEN** `duq login --status` runs with `DUQ_ENGINE=native`, its address and its time limit, and no
  `DUQ_POSTGRES_DSN`
- **THEN** it exits with 2 and one error line naming `DUQ_POSTGRES_DSN`

#### Scenario: Pipeline: A signed-out engine answers its status with 3
- **GIVEN** an engine adapter that keeps its sign-in, and none kept
- **WHEN** `duq login --status` is called through the program's function
- **THEN** it returns 3 and has written nothing

#### Scenario: Pipeline: The status of a kept sign-in asks no provider
- **GIVEN** an engine adapter without a runtime that keeps its sign-in, a key kept in the store of secrets, and a
  provider no request reaches
- **WHEN** `duq login --status` is called through the program's function
- **THEN** it returns 0 and has written nothing

## ADDED Requirements

### Requirement: The adapter's own question is asked by a flag of its own
`duq login --accepted` SHALL exit with 0 when the adapter's `SignedIn` reports true, with 3 when false, and with 2 on
an error; `SignedIn` may ask the adapter's runtime or its provider. A kept sign-in SHALL exist only for an adapter
that declares `Credentials`: `duq login --status` of any other SHALL exit with 2 and
`duq: DUQ_ENGINE: the engine keeps no sign-in`.

#### Scenario: Pipeline: An engine that keeps no sign-in has no status
- **GIVEN** an engine adapter with a runtime that keeps nothing of its sign-in, and a `DUQ_ENGINE_COMMAND` that does
  not exist
- **WHEN** `duq login --status` and `duq login --accepted` are each called through the program's function
- **THEN** the first returns 2 with `duq: DUQ_ENGINE: the engine keeps no sign-in` and has started nothing, and the
  second returns 2 with one line that begins with `duq: DUQ_ENGINE_COMMAND:`

#### Scenario: Pipeline: The adapter's question of a kept key reaches the provider
- **GIVEN** an engine adapter without a runtime that keeps its sign-in, a key kept in the store of secrets, and a
  provider no request reaches
- **WHEN** `duq login --accepted` is called through the program's function
- **THEN** it returns 2 with the error of the request to the provider

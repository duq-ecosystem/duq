## MODIFIED Requirements

### Requirement: The key is the sign-in of the native engine

`duq login` with the engine `native` SHALL ask `API key of the model provider` in Duq's field, SHALL check the key with
`GET <URL>/models`, and SHALL keep an accepted key in the database. A refused key SHALL be refused with
`the provider refused this key` under the field, which stays for the next key, keeping nothing. The kept key SHALL be
the engine's kept sign-in; whether the provider accepts it SHALL be asked by `duq login --accepted` alone.

#### Scenario: Login keeps an accepted key
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and K is entered
- **THEN** it exits with 0, and `duq login --status` exits with 0
- **AND** the table `secrets` holds the row `engine/native`, and the engine's directory holds no file

#### Scenario: Refused key is asked again
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and a key the provider refuses is entered, then K in its place
- **THEN** it has shown `the provider refused this key` once, under the field, and exits with 0

#### Scenario: Engine with a revoked key is signed out
- **GIVEN** the engine `native` with a kept key that the provider no longer accepts
- **WHEN** `duq login --accepted` runs, then `duq login --status`
- **THEN** the first exits with 3 and the second with 0
- **AND** the install command on a terminal asks `API key of the model provider`

#### Scenario: Pipeline: A kept key the provider refuses is kept and not accepted
- **GIVEN** a kept key and a provider that answers 401
- **WHEN** `duq login --accepted` and `duq login --status` run
- **THEN** the first exits with 3 and the second with 0

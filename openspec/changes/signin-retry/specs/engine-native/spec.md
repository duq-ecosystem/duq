## MODIFIED Requirements

### Requirement: The key is the sign-in of the native engine
`duq login` with the engine `native` SHALL ask `API key of the model provider` in Duq's field, SHALL check the key with
`GET <URL>/models`, and SHALL keep an accepted key in the database. A refused key SHALL end the attempt with the refusal
`the provider refused this key`, keeping nothing, and the key SHALL be asked again. The engine SHALL be signed in when
the provider accepts the kept key.

#### Scenario: Login keeps an accepted key
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and K is entered
- **THEN** it exits with 0, and `duq login --status` exits with 0
- **AND** the table `credentials` holds K for the engine `native`, and the engine's directory holds no file

#### Scenario: Refused key is asked again
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and a key the provider refuses is entered, then K
- **THEN** it has shown `the provider refused this key` once and exits with 0

#### Scenario: Engine with a revoked key is signed out
- **GIVEN** the engine `native` with a kept key that the provider no longer accepts
- **WHEN** `duq login --status` runs
- **THEN** it exits with 1

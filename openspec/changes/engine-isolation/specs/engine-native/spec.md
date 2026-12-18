## MODIFIED Requirements

### Requirement: The key is the sign-in of the native engine
`duq-gateway login` with the engine `native` SHALL ask `API key of the model provider` in Duq's field, SHALL check the key with
`GET <URL>/models`, and SHALL keep an accepted key in the store of secrets. A refused key SHALL end the attempt with the refusal
`the provider refused this key`, keeping nothing, and the key SHALL be asked again. The engine SHALL be signed in when
the provider accepts the kept key.

#### Scenario: Login keeps an accepted key
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq-gateway login` runs and K is entered
- **THEN** it exits with 0, and `duq-gateway login --status` exits with 0
- **AND** the store of secrets holds K under `engine/native`, and the engine's directory holds no file

#### Scenario: Refused key is asked again
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq-gateway login` runs and a key the provider refuses is entered, then K
- **THEN** it has shown `the provider refused this key` once and exits with 0

#### Scenario: Engine with a revoked key is signed out
- **GIVEN** the engine `native` with a kept key that the provider no longer accepts
- **WHEN** `duq-gateway login --status` runs
- **THEN** it exits with 1

### Requirement: Ctrl-C at the key question interrupts the sign-in
On a terminal, Ctrl-C at the question `API key of the model provider` SHALL end `duq-gateway login` with the single line
`duq-gateway: interrupted` on standard error, on a line of its own, and the exit status 130, with the terminal restored and no
key kept. The install command SHALL then end as an interruption.

#### Scenario: Ctrl-C at the key question ends the sign-in
- **GIVEN** `duq-gateway login` with the engine `native` without a key, at `API key of the model provider` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** it exits with 130, standard error is `duq-gateway: interrupted`, shown on a line of its own, the terminal echoes and
  edits lines again, and `duq-gateway login --status` exits with 1

#### Scenario: Ctrl-C at the key question ends the installer
- **GIVEN** the install command with the engine `native` at `API key of the model provider` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq-gateway: interrupted` once, on a line of its own, ends with the status 130, and the shell
  prompt returns

#### Scenario: Pipeline: Ctrl-C at the key question ends its line
- **GIVEN** the field of a sign-in's question on a terminal, with `sk-` typed
- **WHEN** Ctrl-C is pressed
- **THEN** the sign-in returns the interruption, and what is written next starts on a row of its own


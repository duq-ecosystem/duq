## MODIFIED Requirements

### Requirement: The key is the sign-in of the native engine
The sign-in of the engine `native` SHALL ask for the API key in the sign-in dialogue, SHALL check it with
`GET <URL>/models`, and SHALL keep an accepted key in the database. A refused key SHALL end the attempt with
`the provider refused this key`. The engine SHALL be signed in when the provider accepts the kept key.

#### Scenario: Login keeps an accepted key
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** the owner sends K in the sign-in dialogue
- **THEN** `duq login --status` exits with 0
- **AND** the table `credentials` holds K for the engine `native`, and the engine's directory holds no file

#### Scenario: Refused key is asked again
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** the owner sends a key the provider refuses, then any message, then K
- **THEN** the owner receives `The sign-in failed: the provider refused this key. Send me any message to try again.`,
  then the question of the key again, then `Signed in.`

#### Scenario: Engine with a revoked key is signed out
- **GIVEN** the engine `native` with a kept key that the provider no longer accepts
- **WHEN** `duq login --status` runs
- **THEN** it exits with 1

## REMOVED Requirements

### Requirement: The key question shows its input and asks again after an empty answer
**Reason**: The key is no longer asked in a terminal.
**Migration**: The key is asked in the sign-in dialogue of `channel-setup`, where an answer of only spaces is asked
again.

### Requirement: Ctrl-C at the key question interrupts the sign-in
**Reason**: The key is no longer asked in a terminal.
**Migration**: None: the dialogue in the channel has no Ctrl-C; the installer's Ctrl-C is under `The installer follows
the sign-in` of `channel-setup`.

## MODIFIED Requirements

### Requirement: The key is the sign-in of the native engine
`duq login` with the engine `native` SHALL ask `API key of the model provider` in Duq's field, SHALL check the key with
`GET <URL>/models`, and SHALL keep an accepted key in the database. A refused key SHALL end `duq login` with the status
1 and `duq: the provider refused this key`, keeping nothing. The engine SHALL be signed in when the provider accepts the
kept key.

#### Scenario: Login keeps an accepted key
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and K is entered
- **THEN** it exits with 0, and `duq login --status` exits with 0
- **AND** the table `credentials` holds K for the engine `native`, and the engine's directory holds no file

#### Scenario: Refused key is asked again
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and a key the provider refuses is entered, then the install command runs again and K is
  entered
- **THEN** the first ends with `duq: the provider refused this key`, and the second ends with `Duq is installed.`

#### Scenario: Engine with a revoked key is signed out
- **GIVEN** the engine `native` with a kept key that the provider no longer accepts
- **WHEN** `duq login --status` runs
- **THEN** it exits with 1

### Requirement: The key question shows its input and asks again after an empty answer
The question `API key of the model provider` SHALL show what is typed or pasted. On a terminal a bracketed paste SHALL
yield the pasted text without its markers. An empty answer SHALL be asked again, with `The answer is empty.`, without
asking the provider.

#### Scenario: Pasted key is shown and accepted
- **GIVEN** the install command with the engine `native` at `API key of the model provider` on a terminal, and a key K
  the provider accepts
- **WHEN** the owner pastes K and presses Enter
- **THEN** the terminal shows K in the field, and the command goes on to `Starting Duq`

#### Scenario: Empty key is asked again
- **GIVEN** the install command with the engine `native` at `API key of the model provider`
- **WHEN** the owner presses Enter with nothing typed
- **THEN** the field stays with `The answer is empty.` under it

### Requirement: Ctrl-C at the key question interrupts the sign-in
On a terminal, Ctrl-C at the question `API key of the model provider` SHALL end `duq login` with the single line
`duq: interrupted` on standard error, on a line of its own, and the exit status 130, with the terminal restored and no
key kept. The install command SHALL then end as an interruption.

#### Scenario: Ctrl-C at the key question ends the sign-in
- **GIVEN** `duq login` with the engine `native` without a key, at `API key of the model provider` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** it exits with 130, standard error is `duq: interrupted`, shown on a line of its own, the terminal echoes and
  edits lines again, and `duq login --status` exits with 1

#### Scenario: Ctrl-C at the key question ends the installer
- **GIVEN** the install command with the engine `native` at `API key of the model provider` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted` once, on a line of its own, ends with the status 130, and the shell
  prompt returns

#### Scenario: Pipeline: Ctrl-C at the key question ends its line
- **GIVEN** the field of a sign-in's question on a terminal, with `sk-` typed
- **WHEN** Ctrl-C is pressed
- **THEN** the sign-in returns the interruption, and what is written next starts on a row of its own

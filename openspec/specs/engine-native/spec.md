# engine-native Specification

## Purpose

Duq's own engine: the adapter `native` calls a model by the chat completion protocol of a provider, with the API key
as its sign-in.

## Requirements

### Requirement: The native engine calls a model by API
The engine adapter `native` SHALL make one `POST <URL>/chat/completions` per step, with the key as a bearer token,
and SHALL send the model, the system text as the first message, the summary, and the messages of the context. It
SHALL keep no session and SHALL keep the contract of every engine adapter.

#### Scenario: Core answers through the native engine
- **GIVEN** a running core with the engine `native`, signed in with a key the provider accepts
- **WHEN** the owner sends `hello`
- **THEN** the owner receives the model's answer
- **AND** the data of `model.replied` holds the token counts the provider reported and an empty session

#### Scenario: Native engine names the model of the configuration
- **GIVEN** a running core with the engine `native`
- **WHEN** the owner sends a message
- **THEN** the request to the provider names the model `models.json` names for the level `default` of `native`

### Requirement: The engine's limits come from the configuration
The core SHALL read `DUQ_ENGINE_TIMEOUT`, a number of seconds above zero, and SHALL refuse to start without it. For
an engine that calls a provider it SHALL refuse to start unless `DUQ_ENGINE_URL` is an absolute `http` or `https`
address.

#### Scenario: Core refuses an engine time limit of zero
- **WHEN** the core is started with `DUQ_ENGINE_TIMEOUT` set to `0`
- **THEN** it exits with a non-zero code and its error names `DUQ_ENGINE_TIMEOUT`

#### Scenario: Core refuses the native engine without an address
- **WHEN** the core is started with the engine `native` and an empty `DUQ_ENGINE_URL`
- **THEN** it exits with a non-zero code and its error names `DUQ_ENGINE_URL`

### Requirement: The key is the sign-in of the native engine
`duq login` with the engine `native` SHALL ask for the API key, SHALL check it with `GET <URL>/models`, and SHALL
keep an accepted key in the database. It SHALL print
`The provider refused this key.` and ask again for a refused key. The engine SHALL be signed in when the provider
accepts the kept key.

#### Scenario: Login keeps an accepted key
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and K is entered
- **THEN** it exits with 0, and `duq login --status` exits with 0
- **AND** the table `credentials` holds K for the engine `native`, and the engine's directory holds no file

#### Scenario: Refused key is asked again
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and a key the provider refuses, then K are entered
- **THEN** it has printed `The provider refused this key.` once and exits with 0

#### Scenario: Engine with a revoked key is signed out
- **GIVEN** the engine `native` with a kept key that the provider no longer accepts
- **WHEN** `duq login --status` runs
- **THEN** it exits with 1

### Requirement: The native engine names the provider's refusals
A response of the provider with a status other than 200 SHALL fail the step. The status 401 SHALL be the signed-out
error; the status 402 SHALL be `the model provider's balance is used up.`; any other SHALL be
`the model provider answered <status>: <message>`, with the message of the provider's error.

#### Scenario: Used-up balance is named
- **GIVEN** a running core with the engine `native` whose provider answers 402
- **WHEN** the owner sends a message
- **THEN** the answer is `Turn failed: the model provider's balance is used up.`

#### Scenario: Provider error is shown with its message
- **GIVEN** a running core with the engine `native` whose provider answers with a status S other than 200, 401 and
  402 and an error with the message M
- **WHEN** the owner sends a message
- **THEN** the answer is `Turn failed: the model provider answered S: M`

### Requirement: Production keeps its engine
The deployment of this change SHALL leave the production server on the engine it runs.

#### Scenario: Pipeline: production answers on its engine
- **WHEN** the commit of this change is deployed by the pipeline
- **THEN** the `.env` of the production server holds the same `DUQ_ENGINE` as before, and `DUQ_ENGINE_TIMEOUT`
- **AND** the owner sends a message and gets an answer

### Requirement: The key question shows its input and asks again after an empty answer
The question `API key of the model provider:` SHALL show what is typed or pasted. On a terminal a bracketed paste
SHALL yield the pasted text without its markers, and a control key that does not edit the line SHALL add nothing. An
empty answer SHALL be asked again without asking the provider.

#### Scenario: Pasted key is shown and accepted
- **GIVEN** the install command with the engine `native` at `API key of the model provider:` on a terminal in
  bracketed paste mode, and a key K the provider accepts
- **WHEN** the owner pastes K and presses Enter
- **THEN** the terminal shows K after the question, and the command goes on without `The provider refused this key.`

#### Scenario: Empty key is asked again
- **GIVEN** the install command with the engine `native` at `API key of the model provider:`
- **WHEN** the owner presses Enter with nothing typed, or after a control key such as Ctrl+V that the terminal does
  not paste on
- **THEN** the question is shown again, without `The provider refused this key.`

### Requirement: Ctrl-C at the key question interrupts the sign-in
On a terminal, Ctrl-C at the question `API key of the model provider:` SHALL end the question's line and end
`duq login` with the single line `duq: interrupted` on standard error, on a line of its own, and the exit status 130,
with the terminal restored and no key kept. The install command SHALL then end as an interruption.

#### Scenario: Ctrl-C at the key question ends the sign-in
- **GIVEN** `duq login` with the engine `native` without a key, at `API key of the model provider:` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** it exits with 130, standard error is `duq: interrupted`, shown on a line of its own, the terminal echoes and
  edits lines again, and `duq login --status` exits with 1

#### Scenario: Ctrl-C at the key question ends the installer
- **GIVEN** the install command with the engine `native` at `API key of the model provider:` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted` once, on a line of its own, ends with the status 130, and the shell
  prompt returns

#### Scenario: Pipeline: Ctrl-C at the key question ends its line
- **GIVEN** the key question on a terminal, with `sk-` typed
- **WHEN** Ctrl-C is pressed
- **THEN** the sign-in returns the interruption, and what is written next starts on a new line after `sk-`

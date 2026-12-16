# engine-native Specification

## Purpose

Duq's own engine: the adapter `native` calls a model by the chat completion protocol of a provider, with the API key
as its sign-in.

## Requirements

### Requirement: The native engine calls a model by API
The engine adapter `native` SHALL make one `POST <URL>/chat/completions` per step, with the key as a bearer token,
and SHALL send the model, the system text as the first message, the summary, and the messages of the context. It
SHALL keep no session and SHALL pass every scenario of the engine conformance suite.

#### Scenario: Core answers through the native engine
- **GIVEN** a running core with the engine `native`, the chat API double and a signed-in engine
- **WHEN** the owner sends `hello`
- **THEN** the answer is `echo: hello`
- **AND** the data of `model.replied` holds the reasoning `thinking: hello`, the usage
  `{"input_tokens":100,"output_tokens":10}` and an empty session

#### Scenario: Native engine names the model of the configuration
- **GIVEN** a running core with the engine `native` and the model `m-1`
- **WHEN** the owner sends `!model`
- **THEN** the answer is `echo: m-1`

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
keep an accepted key in the file `key` of the engine's directory, readable by its owner only. It SHALL print
`The provider refused this key.` and ask again for a refused key. The engine SHALL be signed in when the provider
accepts the kept key.

#### Scenario: Login keeps an accepted key
- **GIVEN** the engine `native` without a key and the chat API double that accepts the key `k-1`
- **WHEN** `duq login` runs and `k-1` is entered
- **THEN** it exits with 0, and `duq login --status` exits with 0
- **AND** the file `key` of the engine's directory has the permissions `0600`

#### Scenario: Refused key is asked again
- **GIVEN** the engine `native` without a key and the chat API double that accepts the key `k-1`
- **WHEN** `duq login` runs and `wrong`, then `k-1` are entered
- **THEN** it has printed `The provider refused this key.` once and exits with 0

#### Scenario: Engine with a revoked key is signed out
- **GIVEN** the engine `native` with the key `k-1` and the chat API double that no longer accepts it
- **WHEN** `duq login --status` runs
- **THEN** it exits with 1

### Requirement: The native engine names the provider's refusals
A response of the provider with a status other than 200 SHALL fail the step. The status 401 SHALL be the signed-out
error; the status 402 SHALL be `the model provider's balance is used up.`; any other SHALL be
`the model provider answered <status>: <message>`, with the message of the provider's error.

#### Scenario: Used-up balance is named
- **GIVEN** a running core with the engine `native` and the chat API double
- **WHEN** the owner sends `!balance`
- **THEN** the answer is `Turn failed: the model provider's balance is used up.`

#### Scenario: Provider error is shown with its message
- **GIVEN** a running core with the engine `native` and the chat API double
- **WHEN** the owner sends `!fail`
- **THEN** the answer is `Turn failed: the model provider answered 500: the double failed the call`

### Requirement: Production keeps its engine
The deployment of this change SHALL leave the production server on the engine it runs.

#### Scenario: Pipeline: production answers on its engine
- **WHEN** the commit of this change is deployed by the pipeline
- **THEN** the `.env` of the production server holds the same `DUQ_ENGINE` as before, and `DUQ_ENGINE_TIMEOUT`
- **AND** the owner sends a message and gets an answer

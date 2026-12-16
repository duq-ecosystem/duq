## MODIFIED Requirements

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
- **GIVEN** a running core with the engine `native`
- **WHEN** the owner sends `!model`
- **THEN** the answer is `echo: deepseek-flash`

### Requirement: The key is the sign-in of the native engine
`duq login` with the engine `native` SHALL ask for the API key, SHALL check it with `GET <URL>/models`, and SHALL
keep an accepted key in the database. It SHALL print
`The provider refused this key.` and ask again for a refused key. The engine SHALL be signed in when the provider
accepts the kept key.

#### Scenario: Login keeps an accepted key
- **GIVEN** the engine `native` without a key and the chat API double that accepts the key `k-1`
- **WHEN** `duq login` runs and `k-1` is entered
- **THEN** it exits with 0, and `duq login --status` exits with 0
- **AND** the table `credentials` holds the key for the engine `native`, and the engine's directory holds no file

#### Scenario: Refused key is asked again
- **GIVEN** the engine `native` without a key and the chat API double that accepts the key `k-1`
- **WHEN** `duq login` runs and `wrong`, then `k-1` are entered
- **THEN** it has printed `The provider refused this key.` once and exits with 0

#### Scenario: Engine with a revoked key is signed out
- **GIVEN** the engine `native` with the key `k-1` and the chat API double that no longer accepts it
- **WHEN** `duq login --status` runs
- **THEN** it exits with 1

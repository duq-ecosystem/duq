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

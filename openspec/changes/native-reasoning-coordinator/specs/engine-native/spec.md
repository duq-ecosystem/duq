## MODIFIED Requirements

### Requirement: The libraries of engine-native

The adapter SHALL call the provider by `net/http` with no retry and SHALL write by hand the protocol's types (including `reasoning_content` and `reasoning` deltas and optional `reasoning_effort`), the reading of the stream up to `data: [DONE]` with tool-call delta merging, `do`, and message conversion, using no third-party protocol library.

#### Scenario: Pipeline: A stream that ends before it is done fails the step
- **GIVEN** a transport whose stream carries a content chunk and ends without `data: [DONE]`
- **WHEN** a step runs
- **THEN** it returns the error `the model provider's stream ended early.`

#### Scenario: Pipeline: The model's thinking reaches the watcher
- **GIVEN** a transport whose stream carries `reasoning_content` or `reasoning` chunks and then content chunks, and an engine with optional `ReasoningEffort`
- **WHEN** a step runs with a watcher
- **THEN** the watcher receives messages with the reasoning so far and then the text so far, the reply holds both, and `reasoning_effort` is sent only when configured

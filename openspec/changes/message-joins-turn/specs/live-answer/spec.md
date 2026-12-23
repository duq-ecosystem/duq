## MODIFIED Requirements

### Requirement: Every engine adapter reports the message as it is written
Every engine adapter SHALL, for a call with a watcher, report the model's message each time its runtime reports
progress: a reasoning part with the runtime's own text of the thinking so far once the model has started to think, and
a text part with the text so far as the reply would hold it if the call ended there, an answer that a joined message
continues included. The last report of a call that
succeeds SHALL hold the text of its reply; a call without a watcher SHALL report nothing.

#### Scenario: Engine reports the text before the reply
- **WHEN** a call with a watcher runs with the user message `Count from one to twenty in words.`
- **THEN** it reports at least two messages with text before it returns, each text a beginning of the next
- **AND** the text of its last report is the text of its reply

#### Scenario: Pipeline: The Claude stream lines become reports
- **WHEN** the Claude CLI writes the start of a thinking block, a `thinking_tokens` line, the thinking delta `Count`,
  the start of a text block and the text deltas `Hel` and `lo`
- **THEN** the adapter reports an empty reasoning, the same again, the reasoning `Count`, then the reasoning `Count`
  with the texts `Hel` and `Hello`

#### Scenario: Pipeline: The Claude CLI is asked for its thinking
- **WHEN** the adapter starts the Claude CLI
- **THEN** its arguments hold `--include-partial-messages` and `--thinking-display summarized`

#### Scenario: Pipeline: The provider's chunks become reports
- **WHEN** the provider streams a comment line, a chunk with the reasoning `Think`, a chunk with the content `Hi`, a
  chunk with the finish reason `stop`, a chunk with the usage, then `[DONE]`
- **THEN** the adapter reports the reasoning `Think`, then the reasoning with the text `Hi`, and returns the reply `Hi`
  with that usage

#### Scenario: Pipeline: A provider's stream that ends early fails the call
- **WHEN** the provider's stream ends without `[DONE]`
- **THEN** the call fails with `the model provider's stream ended early.`

#### Scenario: Pipeline: The runtime's chunks become reports
- **WHEN** the Antigravity runtime sends a thought chunk and then the message chunk `again` during a prompt, as the
  recording `lost` holds them
- **THEN** the adapter reports the reasoning of the thought chunk, then that reasoning with the text `again`

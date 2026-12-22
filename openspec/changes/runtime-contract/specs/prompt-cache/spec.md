## MODIFIED Requirements

### Requirement: The Claude and Antigravity engines report the runtime's cache reads
The engine adapters `claude` and `antigravity` SHALL report as `cache_read_input_tokens` the cache reads the runtime
reported for the last model call of the step (`cache_read_input_tokens`, `cachedReadTokens`), zero when it reported none, and as the input
tokens the runtime's input with its cache reads and writes added (`cache_creation_input_tokens`,
`cachedWriteTokens`), a missing count being zero, so the cache reads are never above the input tokens.

#### Scenario: Pipeline: the Claude CLI's cache reads become the cache count
- **WHEN** the last `message_start` event of the CLI's stream reports the usage
  `{"input_tokens":20,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000}` and the last
  `message_delta` event `{"output_tokens":50}`
- **THEN** the call returns 1120 input tokens, 50 output tokens and 1000 input tokens read from the cache

#### Scenario: Pipeline: the Antigravity runtime's cache reads become the cache count
- **WHEN** the runtime's answer to a prompt of one model call reports the usage
  `{"inputTokens":1200,"outputTokens":50,"cachedReadTokens":1000,"cachedWriteTokens":100}`
- **THEN** the call returns 2300 input tokens, 50 output tokens and 1000 input tokens read from the cache

#### Scenario: Pipeline: the Antigravity runtime's input excludes its cache, and the call's input includes it
- **WHEN** the runtime's answer to a prompt of one model call reports the usage
  `{"inputTokens":2146,"outputTokens":7,"cachedReadTokens":12924}`
- **THEN** the call returns 15070 input tokens, 7 output tokens and 12924 input tokens read from the cache

#### Scenario: Pipeline: an Antigravity usage without cache reads reports none
- **WHEN** the runtime's answer to a prompt of one model call reports the usage `{"inputTokens":7,"outputTokens":3}`
- **THEN** the call returns 7 input tokens, 3 output tokens and no input tokens read from the cache

#### Scenario: The second turn on the Claude engine reports its cache reads
- **GIVEN** a running core with the engine `claude` and a signed-in runtime
- **WHEN** the owner sends a message, receives the answer, and then sends a second message and receives its answer
- **THEN** the usage in the data of the second turn's `model.replied` holds `cache_read_input_tokens` above zero and
  not above its `input_tokens`

#### Scenario: A turn on the Antigravity engine records the runtime's cache reads
- **GIVEN** a running core with the engine `antigravity` and a signed-in runtime
- **WHEN** the owner sends a message, receives the answer, and then sends a second message and receives its answer
- **THEN** the usage in the data of the second turn's `model.replied` holds `cache_read_input_tokens` equal to the
  `cachedReadTokens` the runtime reported for that prompt, zero when it reported none, and not above its
  `input_tokens`


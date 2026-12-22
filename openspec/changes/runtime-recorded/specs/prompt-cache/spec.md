## MODIFIED Requirements

### Requirement: The Claude and Antigravity engines report the runtime's cache reads
The engine adapters `claude` and `antigravity` SHALL report as `cache_read_input_tokens` the cache reads the runtime
reported for the last model call of the step (`cache_read_input_tokens`, `cachedReadTokens`), zero when it reported
none, and as the input tokens the runtime's input with its cache reads added, and on `claude` with its cache writes
too (`cache_creation_input_tokens`), a missing count being zero, so the cache reads are never above the input
tokens.

#### Scenario: Pipeline: the Claude CLI's cache reads become the cache count
- **WHEN** the last `message_start` event of the CLI's stream reports the usage
  `{"input_tokens":20,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000}` and the last
  `message_delta` event `{"output_tokens":50}`
- **THEN** the call returns 1120 input tokens, 50 output tokens and 1000 input tokens read from the cache

#### Scenario: Pipeline: the Antigravity runtime's cache reads become the cache count
- **WHEN** the runtime's answer to a prompt of one model call reports the usage
  `{"inputTokens":2364,"outputTokens":100,"cachedReadTokens":46857,"cachedWriteTokens":0}`, as the recording `load`
  holds it
- **THEN** the call returns 49221 input tokens, 100 output tokens and 46857 input tokens read from the cache

#### Scenario: Pipeline: the Antigravity runtime's input excludes its cache, and the call's input includes it
- **WHEN** the runtime's answer to a prompt of one model call reports the usage
  `{"inputTokens":2303,"outputTokens":210,"cachedReadTokens":48069,"cachedWriteTokens":0}`, as the second prompt of
  the recording `card` holds it
- **THEN** the call returns 50372 input tokens, 210 output tokens and 48069 input tokens read from the cache

#### Scenario: Pipeline: an Antigravity usage without cache reads reports none
- **WHEN** the runtime's answer to the first prompt of a new session reports the usage
  `{"inputTokens":48804,"outputTokens":57,"cachedReadTokens":0,"cachedWriteTokens":0}`, as the recording `answer`
  holds it
- **THEN** the call returns 48804 input tokens, 57 output tokens and no input tokens read from the cache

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

## MODIFIED Requirements

### Requirement: The journal records the input tokens read from the cache
The usage of a model call SHALL hold, beside the input and output token counts, `cache_read_input_tokens`: the input
tokens the runtime reported as read from its prompt cache, and zero when it reported none. The data of
`model.replied` and of `context.compacted` SHALL hold it in their usage.

#### Scenario: Pipeline: the journal keeps the cache count of a call
- **GIVEN** a call whose engine reports 1200 input tokens, 1000 of them read from the cache, and 50 output tokens
- **WHEN** its `model.replied` is appended and the journal is read again
- **THEN** the usage in the data of that `model.replied` is
  `{"input_tokens":1200,"output_tokens":50,"cache_read_input_tokens":1000}`

### Requirement: What prompt-cache stores
The capability SHALL store nothing of its own: the field `cache_read_input_tokens` of the usage in the `data` of
`model.replied` and of `context.compacted`, rows of the table `events` that `telegram-text-turn` states. A row
written before the field existed SHALL be read with the count zero. It keeps no secret.

#### Scenario: Pipeline: A usage stored without the cache count is read as zero
- **GIVEN** a journal whose `model.replied` holds the usage `{"input_tokens":7,"output_tokens":3}`
- **WHEN** the agent starts and the owner sends a message
- **THEN** the start succeeds, and the message is answered in the session that `model.replied` names

## ADDED Requirements

### Requirement: The usage of a call is the one value dialog.Usage
The usage SHALL be `dialog.Usage{InputTokens, OutputTokens, CacheReadInputTokens int64}`, stored as
`{"input_tokens":n,"output_tokens":n,"cache_read_input_tokens":n}`. `CacheReadInputTokens` SHALL never be added to
`InputTokens`. `engine.Reply.Usage` carries it from every adapter, and no other type holds token counts. The counts
are a record of the call: the core decides nothing by them.

#### Scenario: Pipeline: The usage is stored under its three names
- **GIVEN** a call whose engine reports 1200 input tokens, 1000 of them read from the cache, and 50 output tokens
- **WHEN** the data of its `model.replied` is read
- **THEN** its `input_tokens` is 1200 and its `cache_read_input_tokens` is 1000, each under its own name

## REMOVED Requirements

### Requirement: The usage of a call is one value of internal/dialog
**Reason**: It stated the size of the context as `InputTokens + OutputTokens`, and its scenario a context limit in
tokens; nothing reads that size: the bound of the context is the engine adapter's. What it stated of the usage is
stated by `The usage of a call is the one value dialog.Usage`.
**Migration**: None.

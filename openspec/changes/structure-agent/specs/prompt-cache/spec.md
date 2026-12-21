## ADDED Requirements

### Requirement: prompt-cache is built of these packages
The capability SHALL be built of `internal/agent/context.go`, the one assembly of what a model call is given, which
only appends to what the call before it gave; `internal/dialog`, whose `Usage` carries the cache count; and the
engine adapters, each of which maps its runtime's own count, stated by their capabilities. It SHALL add no package
and no part of its own.

#### Scenario: Pipeline: A message turn with a command mark keeps the beginning of the context
- **GIVEN** a journal with an answered turn of the owner's `/help`, sent as a command, and the input of a second
- **WHEN** the context of the second turn's call is assembled
- **THEN** it begins with the message `[command /help]`, a line break and `/help`, exactly as the first call gave it

### Requirement: The usage of a call is one value of internal/dialog
The usage SHALL be `dialog.Usage{InputTokens, OutputTokens, CacheReadInputTokens int64}`, stored as
`{"input_tokens":n,"output_tokens":n,"cache_read_input_tokens":n}`. `CacheReadInputTokens` SHALL never be added to
`InputTokens`; the size of the context SHALL be `InputTokens + OutputTokens`. `engine.Reply.Usage` carries it from
every adapter, and no other type holds token counts.

#### Scenario: Pipeline: The cache count does not change the size of the context
- **GIVEN** a call whose engine reports 1200 input tokens, 1000 of them read from the cache, and 50 output tokens,
  and a context limit of 1251
- **WHEN** the owner sends the next message
- **THEN** no `context.compacted` is appended

### Requirement: What prompt-cache stores
The capability SHALL store nothing of its own: the field `cache_read_input_tokens` of the usage in the `data` of
`model.replied` and of `context.compacted`, rows of the table `events` that `telegram-text-turn` states. A row
written before the field existed SHALL be read with the count zero. It keeps no secret.

#### Scenario: Pipeline: A usage stored without the cache count is read as zero
- **GIVEN** a journal whose `model.replied` holds the usage `{"input_tokens":7,"output_tokens":3}`
- **WHEN** the agent starts
- **THEN** the start succeeds, and the size of the context is 10 tokens

### Requirement: prompt-cache reads no variable and uses no library
The capability SHALL read no variable and use no library: the provider's cache is the provider's, switched on by
the unchanged beginning of every request and by nothing Duq configures; Duq sends no cache marker and keeps no
cache of its own.

#### Scenario: The core starts with no variable of a cache
- **GIVEN** the production installation, whose `.env` holds no variable that names a cache
- **WHEN** the owner sends two messages in a row and receives both answers
- **THEN** the usage of the second turn's `model.replied` holds `cache_read_input_tokens` not above its
  `input_tokens`

### Requirement: The budget of prompt-cache
The capability SHALL take no line of working code of its own in `internal/agent`: the assembly it relies on is
counted by `telegram-text-turn`, and the field of the usage by the capability of `internal/dialog`. Its tests in
`internal/agent` SHALL take at most 50 lines.

#### Scenario: The lines of the context assembly are stated when its code changes
- **WHEN** a pull request changes `internal/agent/context.go`
- **THEN** its description states the working lines of the package before and after, the number after not above
  1 000

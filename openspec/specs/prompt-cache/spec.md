# prompt-cache Specification

## Purpose

The calls of a conversation begin the same way, so that a model provider's prompt cache serves them at its lower
price, and the journal records how many input tokens each call read from that cache.

## Requirements

### Requirement: A call begins with the whole request of the call before it
Between compactions without concurrent `kind="talk"` interleaving, every model call SHALL begin with the same system text, summary, and prior messages in order, adding only new outcomes and inputs. Whenever a `Cheap` or `kind="talk"` turn commits, `s.talkGen` SHALL increment and `s.session` SHALL clear; a `Default` reply updates `s.session` only when `t.talkGenAtStart == s.talkGen`.

#### Scenario: Pipeline: the next turn's context continues the previous one
- **GIVEN** a journal with two answered turns and the input of a third
- **WHEN** the context of the third turn's call is assembled
- **THEN** it begins with every message of the context of the second turn's call, in the same order and with the same
  text, followed by the answer of the second turn and the input of the third

#### Scenario: Pipeline: a failed turn keeps the beginning of the context
- **GIVEN** a journal with an answered turn, a failed turn and the input of a third
- **WHEN** the context of the third turn's call is assembled
- **THEN** it begins with every message of the context of the failed turn's call, followed by the failure of that turn
  and the input of the third

#### Scenario: Pipeline: the native request of a turn begins with the request of the turn before
- **GIVEN** the contexts of two successive calls of a conversation with a summary
- **WHEN** the adapter `native` builds the messages of the provider's request for each
- **THEN** every message of the first request but its last is the same, by role and by content, as the message at the
  same place of the second, and the last message of the first is the beginning of the message at its place of the
  second

#### Scenario: Pipeline: Talk turn invalidates stale Default engine session
- **GIVEN** a `Default` turn started at `talkGen == 0` while a `kind="talk"` turn commits (`talkGen == 1`)
- **WHEN** the `Default` turn finishes with session `s-stale`
- **THEN** `s.session` remains empty so the next `Default` call rebuilds from the updated chronological context

### Requirement: A summarising call begins with the context it summarises
The request of a summarising call SHALL begin with the system text, the summary and the messages of the turns it
summarises, as the calls before it sent them, and SHALL add the summarising instruction after them. The first call
after a compaction SHALL begin with the system text, unchanged.

#### Scenario: Pipeline: the summarising call continues the context
- **GIVEN** a journal with three answered turns and the input of a fourth, at the context limit, with one kept turn
- **WHEN** the summarising call of the fourth turn is assembled
- **THEN** it begins with every message of the first two turns as the calls before it sent them, followed by the
  summarising instruction

### Requirement: The journal records the input tokens read from the cache
The usage of a model call SHALL hold, beside the input and output token counts, `cache_read_input_tokens`: the input
tokens the runtime reported as read from its prompt cache, and zero when it reported none. The data of
`model.replied` and of `context.compacted` SHALL hold it in their usage.

#### Scenario: Pipeline: the journal keeps the cache count of a call
- **GIVEN** a call whose engine reports 1200 input tokens, 1000 of them read from the cache, and 50 output tokens
- **WHEN** its `model.replied` is appended and the journal is read again
- **THEN** the usage in the data of that `model.replied` is
  `{"input_tokens":1200,"output_tokens":50,"cache_read_input_tokens":1000}`

### Requirement: The native engine reports the provider's cached tokens
The engine adapter `native` SHALL report as `cache_read_input_tokens` the `prompt_tokens_details.cached_tokens` of the
usage the provider sent for the call, and zero for a usage without it.

#### Scenario: Pipeline: the provider's cached tokens become the cache count
- **WHEN** the provider's stream ends with the usage
  `{"prompt_tokens":1200,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":1000}}`
- **THEN** the call returns 1200 input tokens, 50 output tokens and 1000 input tokens read from the cache

#### Scenario: Pipeline: a usage without cached tokens reports none
- **WHEN** the provider's stream ends with the usage `{"prompt_tokens":7,"completion_tokens":3}`
- **THEN** the call returns 7 input tokens, 3 output tokens and no input tokens read from the cache

#### Scenario: The second turn of a conversation is read from the provider's cache
- **GIVEN** a running core with the engine `native`, signed in with a provider that keeps a prompt cache
- **WHEN** the owner sends a message, receives the answer, and then sends a second message and receives its answer
- **THEN** the usage in the data of the second turn's `model.replied` holds `cache_read_input_tokens` above zero and
  not above its `input_tokens`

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

### Requirement: prompt-cache is built of these packages
The capability SHALL be built of `internal/agent/context.go`, the one assembly of what a model call is given, which
only appends to what the call before it gave; `internal/dialog`, whose `Usage` carries the cache count; and the
engine adapters, each of which maps its runtime's own count, stated by their capabilities. It SHALL add no package
and no part of its own.

#### Scenario: Pipeline: A message turn with a command mark keeps the beginning of the context
- **GIVEN** a journal with an answered turn of the owner's `/help`, sent as a command, and the input of a second
- **WHEN** the context of the second turn's call is assembled
- **THEN** it begins with the message `[command /help]`, a line break and `/help`, exactly as the first call gave it

### Requirement: What prompt-cache stores
The capability SHALL store nothing of its own: the field `cache_read_input_tokens` of the usage in the `data` of
`model.replied` and of `context.compacted`, rows of the table `events` that `telegram-text-turn` states. A row
written before the field existed SHALL be read with the count zero. It keeps no secret.

#### Scenario: Pipeline: A usage stored without the cache count is read as zero
- **GIVEN** a journal whose `model.replied` holds the usage `{"input_tokens":7,"output_tokens":3}`
- **WHEN** the agent starts and the owner sends a message
- **THEN** the start succeeds, and the message is answered in the session that `model.replied` names

### Requirement: prompt-cache reads no variable and uses no library
The capability SHALL read no variable and use no library: the provider's cache is the provider's, switched on by
the unchanged beginning of every request and by nothing Duq configures; Duq sends no cache marker and keeps no
cache of its own.

#### Scenario: The core starts with no variable of a cache
- **GIVEN** the production installation, whose `.env` holds no variable that names a cache
- **WHEN** the owner sends two messages in a row and receives both answers
- **THEN** the usage of the second turn's `model.replied` holds `cache_read_input_tokens` not above its
  `input_tokens`

### Requirement: The usage of a call is the one value dialog.Usage
The usage SHALL be `dialog.Usage{InputTokens, OutputTokens, CacheReadInputTokens int64}`, stored as
`{"input_tokens":n,"output_tokens":n,"cache_read_input_tokens":n}`. `CacheReadInputTokens` SHALL never be added to
`InputTokens`. `engine.Reply.Usage` carries it from every adapter, and no other type holds token counts. The counts
are a record of the call: the core decides nothing by them.

#### Scenario: Pipeline: The usage is stored under its three names
- **GIVEN** a call whose engine reports 1200 input tokens, 1000 of them read from the cache, and 50 output tokens
- **WHEN** the data of its `model.replied` is read
- **THEN** its `input_tokens` is 1200 and its `cache_read_input_tokens` is 1000, each under its own name

## Why

The engine `native` pays the provider for every input token of every call, and a call carries the whole context. The
provider keeps a prompt cache: input tokens it has already seen as the beginning of an earlier request cost far less.
DeepSeek, the provider the adapter is set up for, bills a cached input token of `deepseek-flash` at $0.003 per million
against $0.15 for an uncached one (<https://api-docs.deepseek.com/quick_start/pricing/>), and its cache needs no
parameter: it matches the beginning of a request against earlier requests, word for word
(<https://api-docs.deepseek.com/guides/kv_cache/>). The project owner made the use of this cache mandatory for the
engine `native`.

Duq's calls already begin the same way from turn to turn, but nothing states it, nothing tests it, and the journal
does not show whether the cache was used: the adapter drops the provider's count of cached tokens.

## What Changes

- A requirement states what today only happens to be true: between two compactions, every model call of the
  conversation begins with the whole request of the call before it, unchanged. A test holds it, so a later change that
  puts anything variable at the beginning of the context fails the pipeline.
- The usage of a call gains one count, `cache_read_input_tokens`: of the input tokens, those the runtime read from its
  prompt cache.
- The adapter `native` takes that count from the provider's `usage.prompt_tokens_details.cached_tokens`.
- The adapter `claude` takes it from the CLI's `cache_read_input_tokens`, and the adapter `antigravity` from the
  runtime's `cachedReadTokens`: the project owner asked for the count of every engine.
- The journal keeps the count with the other two in `model.replied` and in `context.compacted`.
- The version is not raised: the owner has not released the current one.

## What is stored

One new field, `cache_read_input_tokens`, in the usage object inside the data of the events `model.replied` and
`context.compacted` of the table `events`. It exists so that the journal (`A-6`) records, for every call, how much of
its input the provider served from the cache: it is the only evidence that the cache works, and what a later telemetry
change will report. An event written before this change has no such field. No table, column or migration is added.

## What is deliberately absent

- No request parameter for the cache: the provider's cache is on for every request and has none.
- No keep-alive call, timer or schedule that keeps the cache warm: the provider clears an unused cache by itself within
  hours to days and offers no control over it.
- No change of what a compaction does to the context: the call after a compaction begins with a new summary and reads
  only the system text from the cache. This is the price of a compaction and stays.
- No count of the tokens written to a cache.
- No cost in money, no price table, no use of the provider's off-peak hours.
- No message, command or report to the owner about the cache: the count is in the journal only, until telemetry.
- No failure for a provider that reports no cached tokens: the count is then zero, which is what the provider said.
- No change of what the engines `claude` and `antigravity` send to their runtimes: only the count is taken from what
  the runtimes already report.
- No change of the input token count of any engine: `claude` still reports the sum of the CLI's input, cache write and
  cache read tokens, `antigravity` the runtime's `inputTokens`.
- No change of the size of the context: it stays the sum of the input and output tokens, and the new count is a part of
  the input tokens.

## Capabilities

### New Capabilities

- `prompt-cache`: the calls of a conversation begin the same way so that a provider's prompt cache serves them; the
  journal records how many input tokens each call read from the cache; every engine adapter reports that count.

### Modified Capabilities

None. `Journal events have one form` of `architecture` and `A compaction is recorded in the journal` of
`context-compaction` state that the events hold the input and output token counts, which stays true; `prompt-cache`
states the count that is added to them. `The native engine calls a model by API` of `engine-native` states what the
adapter sends, which does not change; `The Claude engine runs the Claude Code CLI` of `engine-claude` states the input
and output token counts, which do not change.

## Impact

- `internal/dialog/dialog.go`: `Usage` gains `CacheReadInputTokens`.
- `internal/engine/native/native.go`: the usage of a chunk reads `prompt_tokens_details.cached_tokens`; `reply` returns
  it; its tests.
- `internal/engine/claude/process.go`: `outcome` returns the CLI's `cache_read_input_tokens` as the count; its test.
- `internal/engine/antigravity/runtime.go`: `prompt` returns the runtime's `cachedReadTokens` as the count; its test.
- `internal/agent/events_test.go`, `internal/engine/native/native_test.go`: the tests of the unchanged beginning of
  successive requests.
- `AGENTS.md`: the row of `internal/dialog` names the cache count of a call's usage.
- `docs/capabilities.md`: the row of `prompt-cache`.
- No new dependency, process, table, bus message or configuration variable.

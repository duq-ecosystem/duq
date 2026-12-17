## Context

The engine `native` (`internal/engine/native/native.go`) sends the whole context in every call: the system text, the
summary as a user message, then the text of every message (`messages`). The agent assembles that context from the
journal (`internal/agent/events.go`, `state.messages`): the entries of the turns up to the current one, in journal
order. An entry is never rewritten; a compaction replaces the summarised entries with a new summary.

The provider's cache, from its documentation:

- DeepSeek, Context Caching (<https://api-docs.deepseek.com/guides/kv_cache/>): on for every request, no parameter. A
  request hits the cache when it begins with a prefix the provider has kept; a prefix is kept at the end of the user
  input and at the end of the model output of every request. Its example of a hit is a multi-round conversation: the
  second request repeats the first and adds the answer and the next question. The cache is best effort, is built
  within seconds, and is cleared by the provider when unused, usually within hours to days.
- DeepSeek, Chat Completions API (<https://api-docs.deepseek.com/api/create-chat-completion/>): the usage holds
  `prompt_tokens`, which equals the cache hits plus the misses, and `prompt_tokens_details.cached_tokens`, the same
  number as its own `prompt_cache_hit_tokens`. `prompt_tokens_details.cached_tokens` is also the field of OpenAI's
  chat completion usage, so it is the one an OpenAI-compatible provider sends.
- DeepSeek, Models & Pricing (<https://api-docs.deepseek.com/quick_start/pricing/>): `deepseek-flash` costs $0.003 per
  million cached input tokens off-peak against $0.15 uncached; `deepseek-v4-pro` $0.022 against $0.66.

The standard for the name and the meaning of the count is the OpenTelemetry semantic conventions for generative AI
(`A-19`, <https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/registry/attributes/gen-ai.md>):
`gen_ai.usage.cache_read.input_tokens` is a part of `gen_ai.usage.input_tokens`, and for OpenAI's protocol
`prompt_tokens` already includes the cached tokens.

Read against the code, the context already grows by appending: `system()` is constant within a version; the summary
changes only at a compaction; `state.messages(seq)` returns the entries with a turn up to `seq`; a failed turn adds its
`Turn failed: ...` entry after its input; the summarising call is `messages(through)` plus the instruction. Reasoning
parts are not sent (`Message.Text`), so a model's thinking never shifts the text that follows.

## Goals / Non-Goals

**Goals:** the property "a call begins with the request of the call before it" is stated and held by tests; the
journal shows the cached input tokens of every call; the adapter `native` reports them.

**Non-Goals:** controlling the provider's cache; keeping it warm; changing compaction; the cache counts of `claude` and
`antigravity`; any report to the owner; cost in money.

## Decisions

### D-1. The count: `CacheReadInputTokens`, a part of `InputTokens`

`dialog.Usage` gains `CacheReadInputTokens int64` with the JSON name `cache_read_input_tokens`, written always (no
`omitempty`), after `OutputTokens`. The name and the meaning follow `gen_ai.usage.cache_read.input_tokens`: it is a
part of `InputTokens`, never added to it. `state.size` stays `InputTokens + OutputTokens`.

Alternative rejected: a count of uncached tokens. The convention and both protocols name the cached part.

### D-2. The adapter `native` reads `prompt_tokens_details.cached_tokens`

`usage` in `native.go` gains `PromptTokensDetails struct{ CachedTokens int64 }` with the JSON names
`prompt_tokens_details` and `cached_tokens`; `reply` returns it as `CacheReadInputTokens`. A usage without the object
decodes to zero, which is the provider saying it read nothing from a cache.

Alternative rejected: DeepSeek's own `prompt_cache_hit_tokens`. It is the same number under a name only DeepSeek
sends; the adapter serves any OpenAI-compatible provider.

### D-3. No code changes the order or the text of the context

The assembly of the context and `messages` of the adapter stay as they are. The change adds only tests of the property:

- `internal/agent/events_test.go`: folding the events of the scenarios `the next turn's context continues the previous
  one`, `a failed turn keeps the beginning of the context` and `the summarising call continues the context`, and
  comparing `state.messages` of successive turns and `state.messages(state.cut(...))` entry by entry.
- `internal/engine/native/native_test.go`: `messages` of two successive requests with a summary, compared message by
  message; the last message of the first request is compared as a prefix, because `messages` joins neighbouring
  messages of one role and the first request ends with the user message that the second one continues.

These tests pass on their first run: they are regression tests of behaviour that already works (`AGENTS.md`,
Boundaries). The tests of D-1 and D-2 fail first.

### D-4. The journal keeps the count with no migration

`repliedData` and `compactedData` hold `dialog.Usage`, so the field reaches the data of `model.replied` and
`context.compacted` by D-1 alone. `apply` in `events.go` decodes an older event, which has no such field, to zero; no
code reads the count yet.

## Risks / Trade-offs

- The provider's cache is best effort: a call may report zero cached tokens with nothing wrong on Duq's side. → The
  production scenario asserts the second turn of a fresh conversation, the provider's own example of a hit; a zero
  there is investigated against the request Duq sent, not retried until it passes.
- Every compaction makes the next call uncached but for the system text. → Accepted: the compaction exists to shorten
  the context, and the summarising call itself is served from the cache up to its instruction.
- A new version with a changed system text makes the first call after the deployment uncached. → Accepted: one call.
- The engines `claude` and `antigravity` report zero although their runtimes read from a cache. → Stated in the
  proposal as absent; the field's meaning for them is "not reported to Duq".

## Migration Plan

None: no table, column, variable or message changes. A rollback to the previous image reads the new events as before,
ignoring the field.

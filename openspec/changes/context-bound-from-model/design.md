## Context

`context-fits-request` made the engine adapter the owner of the bound of a context: `adapter.Adapter.Fits` tells
whether one request of the engine carries the context, and `turns.fit` (`internal/agent/turns.go`) summarises until
it does. The adapters `claude` and `native` answer by a constant of 150,000 bytes that no measurement and no
document gives.

## The facts

Read on 22.12.2026.

**What an adapter can count before a call.**

| Adapter | Bytes of the text it sends | Tokens, exactly |
|---|---|---|
| `antigravity` | Yes: `transcript.Prompt` | Not needed: the CLI's bound is measured in bytes (`context-fits-request`, The measurements) |
| `claude` | Yes: the system text and `transcript.Prompt` (`internal/engine/claude/claude.go`, `timed`; `process.go`, `--system-prompt`) | No. The provider publishes no tokenizer of its current models. Its count-tokens endpoint takes an API key (`x-api-key`) and returns "an **estimate**" (https://platform.claude.com/docs/en/build-with-claude/token-counting); the adapter signs in by a subscription token given to the CLI and holds no API key, and the stream-json protocol of the CLI has no request that counts a text before it is sent |
| `native` | Yes: the contents of `messages(req)` and the arguments of their tool calls (`internal/engine/native/wire.go`) | No. The provider has no count endpoint; it offers "demo tokenizer code" as a zip to download and says "the conversion ratios can vary" between models (https://api-docs.deepseek.com/quick_start/token_usage). The adapter serves any OpenAI-compatible provider, and a tokenizer is a model's |

Both providers report the tokens of a call in its usage, after the call.

**What is done with a request larger than the window.**

- Claude API: "If the input alone already exceeds the model's context window, the API returns a 400
  `invalid_request_error` ("prompt is too long") on every model." A request whose input and `max_tokens` together
  exceed the window is accepted; the generation stops with `model_context_window_exceeded` when it reaches the
  window (https://platform.claude.com/docs/en/build-with-claude/context-windows, Context window overflow behavior).
- Claude Code CLI: with auto-compaction off, "sessions stop ... with the context-limit error instead of compacting"
  (https://code.claude.com/docs/en/model-config, Turn off 1M context); "In `-p` output and the transcript, the text
  stays `Prompt is too long`" (https://code.claude.com/docs/en/errors#prompt-is-too-long). The adapter starts the CLI
  with `DISABLE_AUTO_COMPACT=1` (`internal/engine/claude/claude.go`, `command`), which the documentation says turns
  off automatic and idle compaction (https://code.claude.com/docs/en/env-vars), and returns a result line that is an
  error as `the Claude CLI failed: ...` (`claude.go`, `result`). The turn fails; nothing is cut.
- DeepSeek: not documented. The list of error codes names none for a request over the window
  (https://api-docs.deepseek.com/quick_start/error_codes); the API reference says only "The total length of input
  tokens and generated tokens is limited by the model's context length" and that the finish reason `length` may mean
  "the conversation exceeded the max context length" (https://api-docs.deepseek.com/api/create-chat-completion). The
  adapter fails the step on any status but 200 and on `length` (`native.go`, `finished`; `wire.go`, `do`).

**The windows.**

| Model | Context window | Longest answer | Page |
|---|---|---|---|
| `claude-opus-5-5` | 1M tokens | 128K tokens | https://platform.claude.com/docs/en/about-claude/models/overview, All models |
| `claude-haiku-5-5` | 1M tokens | 128K tokens | the same |
| `deepseek-flash` | 1M | 384K (393216) | https://api-docs.deepseek.com/quick_start/pricing; `max_tokens` "between 1 and 384K (393216)" in https://api-docs.deepseek.com/api/create-chat-completion |
| `deepseek-v4-pro` | 1M | 384K (393216) | the same |

In the Claude Code CLI these two models "run with the 1M window by default", on every plan
(https://code.claude.com/docs/en/model-config, Extended context).

**What must stay free.** "Everything in the request counts toward the context window: the system prompt, every
message in `messages` (including tool results, images, and documents), and your tool definitions. The output Claude
generates for the turn, including its extended thinking, counts too" (the page of the context windows above). So
the answer needs room, and the most it takes is the model's longest answer. Neither adapter sets the length of an
answer: the Claude Code CLI asks for the model's own (`CLAUDE_CODE_MAX_OUTPUT_TOKENS`: "Defaults and caps vary by
model"), DeepSeek's default is 8K to 128K by the mode of thinking.

**A token and a byte.** "Tokens are the smallest individual units of a language model, and can correspond to words,
subwords, characters, or even bytes (in the case of Unicode)" (https://platform.claude.com/docs/en/about-claude/glossary).
A token of a text is at least one byte of it, so a text of `n` bytes is at most `n` tokens.

## Structure

| Name | What changes | Decision |
|---|---|---|
| `models.json` | `levels`, the table as it was; `windows`, by model: `context` and `output`, in tokens | D-1 |
| `models.Table`, `models.Window` | A struct of `Levels` and `Windows` in place of the map of levels | D-1 |
| `adapter.Window`, `adapter.Window.RequestBytes` | New: what the table states of a model, and the bytes of a request it carries; fails for a window that leaves none | D-2 |
| `adapter.Adapter.Text`, `adapter.Adapter.RequestBytes` | In place of the field `Fits`: the adapter's measure and its bound | D-3 |
| `adapter.Adapter.Fits` | A method: the one comparison of the measure with the bound | D-3 |
| `claude.Fits`, `native.Fits`, `antigravity.Fits`, `requestBytes` of `claude` and `native` | Deleted | D-3 |
| `fits`, `modelsTable` (`cmd/duq/core.go`) | New: the checked table, and the measure of the core's engine on the model of the level `default`; an error names the model | D-4 |

No package, port method, table, message of `proto/`, variable or library is added. `internal/models` stays imported
by `cmd/duq` alone: `cmd/duq` converts `models.Window` to `adapter.Window`.

## Decisions

- **D-1 The window is a fact of the model and stands in the table of models.** `windows` is keyed by the model's
  name, so a model two levels name has its window once. A model whose engine is bounded by something else has no
  entry: the bound of `antigravity` is the CLI's, and a number nobody reads is not kept.

- **D-2 The unit is bytes, and the bound in bytes is the window less the longest answer.** Bytes are the one size
  either adapter can know before a call (The facts). A text of `n` bytes is at most `n` tokens, so a text of at
  most `context − output` bytes leaves the model its longest answer whatever the text is. No number of the rule is
  chosen: both are the provider's, and the factor between a byte and a token is the bound one, not an average.

  The price is that the rule is stricter than the window: by the provider's own averages a text of that many bytes
  is a quarter to a half of that many tokens ("1M tokens is roughly ... 2.5M Unicode characters", the page of the
  models; "1 English character ≈ 0.3 token", "1 Chinese character ≈ 0.6 token", the page of DeepSeek's token usage).

  *Rejected:* an average ratio of bytes to tokens. Each published one is an approximation for one language and one
  tokenizer ("the conversion ratios can vary"); a conversation in another language would be sent over the window,
  and the ratio would be a constant chosen by Duq.

  *Rejected, and the alternative to compare with:* counting tokens exactly. For `claude` it needs an API key the
  subscription does not give, and returns an estimate; for `native` it needs a tokenizer of each model of each
  provider, a new dependency and a file per model. It would summarise two to four times later. It is another
  change, with its dependency named.

- **D-3 The adapter declares its measure and its bound; one function compares them.** `Text` is what the adapter
  sends: for `antigravity` the prompt that builds a new session; for `claude` that prompt and the system text; for
  `native` the contents of its messages and the arguments of their tool calls, as before. `RequestBytes` is
  `adapter.Window.RequestBytes` for `claude` and `native`, and the constant 191,589 for `antigravity`.
  `adapter.Adapter.Fits(window)` returns the predicate the application is given, `Text(req) <= RequestBytes`.

  *Rejected:* a predicate per adapter that takes the window. The comparison would be written three times, and the
  adapter of a runtime with its own bound would take a window it ignores.

- **D-4 A model without a window stops the core.** `adapter.Window.RequestBytes` fails for a window whose context is
  not above its output, the window the table does not state included; `fits` of `cmd/duq` names the model and the
  adapter in the error, and the core does not start. The bound is read once, at the start: the core runs on one
  engine and one level from start to stop.

## Risks

- **What is not text is not counted**: the tool definitions and the frame of each message count toward the window
  and not toward `Text`, and the tool calls of one step add to the request after it was measured. A request the
  provider finds over the window fails the turn with the provider's error; it is not cut. The distance between a
  byte and a token leaves them more than half of the window on any text of the published averages.
- **DeepSeek's answer to a request over the window is not documented.**
- **A bound of the Claude Code CLI on one user message is not measured.** `context-fits-request` recorded the same;
  the request of a new session may now be 872,000 bytes of one message in place of 150,000.
- **On `native` a call costs more**: up to 606,784 bytes of text in each call, in place of 150,000.
- **The windows are the documentation's on the day they were read.** A provider that changes a window changes
  nothing in Duq until the table is edited.

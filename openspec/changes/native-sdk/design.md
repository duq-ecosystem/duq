## Decisions

- **D-1 The client.** `New` builds `openai.NewChatCompletionService` and the sign-in `openai.NewModelService` from
  `option.WithBaseURL(cfg.URL), option.WithHTTPClient(&http.Client{Transport: cfg.Transport}), option.WithMaxRetries(0)`
  alone: `openai.NewClient` adds the `OPENAI_*` variables of the machine's environment, which no engine adapter reads
  (`A-3`). The key of a step is given by `option.WithAPIKey` on the call. The adapter's timeout stays `process.Timed`.
  The library sends a key over `https` only: an `http` address of a provider fails the call with the library's error.
- **D-2 A completion.** `complete` calls `Chat.Completions.NewStreaming` with `stream_options.include_usage`, feeds
  each chunk to a `ChatCompletionAccumulator`, and reports to the watcher after each chunk the reasoning and the
  content so far, as `engine.Message` builds them. A stream that ends without a finish reason fails the call as now.
- **D-3 The provider's fields.** `reasoning_content` of a delta is read from the delta's
  `JSON.ExtraFields["reasoning_content"]`; it is sent back on an assistant message that carried tool calls by the
  parameter's `SetExtraFields`, as the hand-written `message.ReasoningContent` is now. The cached tokens are read
  from the usage's `PromptTokensDetails.CachedTokens`, or, when the provider names them
  `prompt_cache_hit_tokens`, from the usage's extra fields; the unit test fixes which the provider's recorded
  stream of the existing tests uses.
- **D-4 Errors.** `*openai.Error` with the status 401 is `engine.ErrSignedOut`; with 402 the used-up balance as now;
  any other is the provider's message as now. `errors.As` replaces `providerError`.
- **D-5 Gone.** `stream.go` whole; of `wire.go` the types `message`, `toolDefinition`, `functionDefinition`,
  `toolCall`, `functionCall`, `toolCallDelta`, `completionRequest`, `chunk`, `completionResponse`, `choice`,
  `usage`, `providerError`, `request` and the function `do`. `checkKey` of `signin.go` calls the library.
- **D-6 The rule.** depguard allows `github.com/openai/openai-go/v4` in `internal/engine/native` only; `A-3` and the
  row of `AGENTS.md` say so.

The existing unit tests of the adapter keep their `http.RoundTripper` and their recorded streams; they are the
regression suite of this change and are not rewritten beyond what a removed type forces.

## Risks

The library's module requires cloud SDKs it uses for other providers; they enter `go.sum` and the scan of
`govulncheck`, not the programs. If the linked program grows by more than the removed code saves in lines, the
report of task 2.1 says by how much.

## From the full reading of the engines (every line, 21.12)

Findings of `full-scan-2026-12-21/result7.md` in the process directory that lie in `internal/engine/native`:

- **R-1** (F5) The replay of a turn's tool rounds is one explicit pass, a round being its calls and their answers,
  written without a closure over mutable variables; the reasoning of a round stays with its round.
- **R-2** (F17) The two errors of a tool call (the provider's and the arguments') have a branch each.
- **R-3** `SignedIn` builds no client per call and reads the answer into nothing named as a list.
- **R-4** Tests: `TestNativeEngineExecutesMultipleToolCallsInOrder` keeps what the first tool test does not show
  (several calls in a round, a second round) and expects `{}` for a call without arguments;
  `TestTextOnlyRequestOmitsToolsAndMatchesLegacyJSON` is named for what it shows; the copy of the port's error
  text beside `errors.Is` is deleted; a test helper fails by `t.Fatal`, not by `panic`; the doubles of
  `engine.Dialogue` and `engine.Credentials` written in the test file stay until a package `enginetest` exists.

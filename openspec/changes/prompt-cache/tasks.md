## 1. Tests

- [x] 1.1 `internal/agent/events_test.go`: `the journal keeps the cache count of a call`: a `model.replied` with the
      usage of the scenario is marshalled to the scenario's JSON, folded, and the size of the context is 1250 (D-1,
      D-4); fails first
- [x] 1.2 `internal/engine/native/native_test.go`: `the provider's cached tokens become the cache count` and `a usage
      without cached tokens reports none` (D-2); the first fails first
- [x] 1.3 `internal/engine/claude/process_test.go`: `the Claude CLI's cache reads become the cache count` (D-5); fails
      first
- [x] 1.4 `internal/engine/antigravity/runtime_test.go`: `the Antigravity runtime's cache reads become the cache count`
      and `an Antigravity usage without cache reads reports none` (D-5); the first fails first
- [x] 1.5 `internal/agent/events_test.go`: `the next turn's context continues the previous one`, `a failed turn keeps
      the beginning of the context`, `the summarising call continues the context` (D-3); regression tests, may pass on
      the first run
- [x] 1.6 `internal/engine/native/native_test.go`: `the native request of a turn begins with the request of the turn
      before` (D-3); a regression test, may pass on the first run

## 2. Code

- [x] 2.1 `internal/dialog/dialog.go`: `Usage.CacheReadInputTokens` (D-1)
- [x] 2.2 `internal/engine/native/native.go`: `usage.PromptTokensDetails`, `reply` returns the count (D-2)
- [x] 2.3 `internal/engine/claude/process.go`: `outcome` returns `cache_read_input_tokens` as the count (D-5)
- [x] 2.4 `internal/engine/antigravity/runtime.go`: `usage`, used by `prompt` (D-5)
- [x] 2.5 `AGENTS.md`, `docs/capabilities.md`: the row of `internal/dialog` names the cache count; the row of
      `prompt-cache` with the next order number and the status `in-progress`

## 3. Checks

- [ ] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [ ] 3.2 Pull request, merged by rebase when `ci` of its commit is green

## 4. Production

- [ ] 4.1 `The second turn of a conversation is read from the provider's cache`: with the engine `native`, two
      messages through the core's inbox, then the usage of the second turn's `model.replied` in the table `events`
- [ ] 4.2 `The second turn on the Claude engine reports its cache reads`: the same with the engine `claude`
- [ ] 4.3 `A turn on the Antigravity engine records the runtime's cache reads`: the same with the engine `antigravity`;
      record the runtime's `inputTokens` and `cachedReadTokens` of that prompt beside the journal's usage

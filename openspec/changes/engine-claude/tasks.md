# Tasks

Every code task is done test first: the scenario's test is written, seen failing for the reason the task names, then
made to pass. No task calls the real CLI or a real model: the facts are in `test/doubles/claude/testdata`.

## 1. Port

- [ ] 1.1 `engine.Prompt` (D-3) and its use by the Antigravity adapter. Verify: all tests pass unchanged.

## 2. The Claude engine

- [ ] 2.1 `test/doubles/claude` (D-4) and its entry in the conformance table. Verify: the suite fails for `claude`
  with "no engine adapter" until 2.2.
- [ ] 2.2 `internal/engine/claude` and its registry line (D-1, D-2). Verify: every conformance scenario passes for
  the three adapters.
- [ ] 2.3 `TestCoreAnswersThroughTheClaudeEngine`, `TestClaudeEngineNamesTheModelOfTheConfiguration`,
  `TestClaudeEngineCountsCachedTokensAsInput`, `TestAPIKeyOfTheEnvironmentDoesNotReachTheCLI`,
  `TestLoginRunsTheSigninOfTheCLI`, `TestUsageLimitOfTheSubscriptionIsNamed`, `TestErrorOfTheCLIIsShownWithItsText`.
  Verify: red, then green.

## 3. Installer

- [ ] 3.1 `TestInstallOffersTheEngineAdapters`, `TestUnknownEngineChoiceIsAskedAgain`,
  `TestInstallWritesTheAddressOfTheChosenEngine` brought to three engines; `TestInstallSetsTheClaudeEngineUp`.
  Verify: red, then green.

## 4. Documents

- [ ] 4.1 D-5. Verify: `openspec validate --all --strict`, lint, the whole test suite and coverage pass.

## 5. Production

- [ ] 5.1 Run the scenario "Pipeline: production answers on its engine after the Claude engine". Verify: both of its
  statements hold.

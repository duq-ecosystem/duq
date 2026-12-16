# Tasks

Every code task is done test first: the scenario's test is written, seen failing for the reason the task names, then
made to pass.

## 1. Port

- [x] 1.1 The errors, `Config.Timeout` and the configuration `DUQ_ENGINE_TIMEOUT` (D-1, D-2); the Antigravity double's
  `!cut`, `!refuse`, `!silent` (D-5). Conformance tests `TestEngineEndsACallAtTheTimeLimit`,
  `TestEngineReportsAnAnswerThatWasCutOff`, `TestEngineReportsARefusal`, `TestEngineReportsAnAnswerWithoutText`,
  `TestEngineTakesUserMessagesInARow`; then the Antigravity adapter (D-4). `TestEngineAnswersFromAContext` loses its
  session check. Verify: red, then green; all tests pass.

## 2. The native engine

- [x] 2.1 `test/doubles/chatapi` (D-5) and its entry in the conformance table. Verify: the suite fails for `native`
  with "no engine adapter" until 2.2.
- [x] 2.2 `internal/engine/native` with `Config.URL`, `Setup.URL`, `DUQ_ENGINE_URL` and its registry line (D-2, D-3).
  Verify: every conformance scenario passes for both adapters.
- [x] 2.3 `TestLoginKeepsAnAcceptedKey`, `TestRefusedKeyIsAskedAgain`, `TestEngineWithARevokedKeyIsSignedOut`.
  Verify: red, then green.
- [x] 2.4 `TestCoreAnswersThroughTheNativeEngine`, `TestNativeEngineNamesTheModelOfTheConfiguration`,
  `TestUsedupBalanceIsNamed`, `TestProviderErrorIsShownWithItsMessage`. `TestCoreRefusesAnEngineTimeLimitOfZero`,
  `TestCoreRefusesTheNativeEngineWithoutAnAddress`. Verify: red, then green.

## 3. Installer

- [x] 3.1 `TestInstallOffersTheEngineAdapters`, `TestUnknownEngineChoiceIsAskedAgain` brought to two engines;
  `TestInstallWritesTheAddressOfTheChosenEngine`, `TestEngineWithoutARuntimeInstallsNone`; then D-6. Verify: red, then
  green.
- [x] 3.2 `TestInstallSwitchesAnInstallationToAnotherEngine`, `TestSameEngineInTheEnvironmentChangesNothing`. Verify:
  red, then green.

## 4. Documents

- [x] 4.1 D-7. Verify: `openspec validate --all --strict`, lint, the whole test suite and coverage pass.

## 5. Production

- [ ] 5.1 Run the scenario "Pipeline: production answers on its engine". Verify: both of its statements hold.

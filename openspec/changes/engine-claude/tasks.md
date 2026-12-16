# Tasks

Every code task is done test first: the scenario's test is written, seen failing for the reason the task names, then
made to pass. No task calls the real CLI or a real model: the facts are in `test/doubles/claude/testdata`.

## 1. The table of models

- [ ] 1.1 `internal/models`, `duq.Models`, `!model` in the doubles of the two engines, and the removal of
  `DUQ_ENGINE_MODEL` and `Setup.Model` (D-1). Tests `TestTableNamesAModelOfEveryLevelForEveryAdapter` (red until 4.2
  for `claude`), `TestCoreCallsTheModelOfTheDefaultLevel`, `TestModelOfTheEnvironmentIsNotRead`,
  `TestNativeEngineNamesTheModelOfTheConfiguration`; the installer's tests brought to an `.env` without a model.
  Verify: red, then green.

## 2. Port

- [ ] 2.1 `engine.Prompt` (D-4) and its use by the Antigravity adapter. Verify: all tests pass unchanged.

## 3. The credentials

- [ ] 3.1 `engine.Credentials`, `internal/credentials/postgres`, the migration, `duq login` with the database, the
  installer's commands, and the native adapter on them (D-7). Tests `TestSigninSurvivesANewEngineDirectory`,
  `TestLoginWithoutADatabaseFails`, `TestLoginKeepsAnAcceptedKey`, `TestInstallSignsASignedoutEngineIn` brought to the
  new scenarios. Verify: red, then green.

## 4. The Claude engine

- [ ] 4.1 `test/doubles/claude` (D-5) and its entry in the conformance table. Verify: the suite fails for `claude`
  with "no engine adapter" until 4.2.
- [ ] 4.2 `internal/engine/claude` and its registry line (D-2, D-3). Verify: every conformance scenario passes for
  the three adapters.
- [ ] 4.3 `TestCoreAnswersThroughTheClaudeEngine`, `TestClaudeEngineKeepsItsProcessBetweenSteps`,
  `TestAPIKeyOfTheEnvironmentDoesNotReachTheCLI`, `TestLoginKeepsTheSubscriptionToken`,
  `TestRefusedTokenSignsTheEngineOut`, `TestUsageLimitOfTheSubscriptionIsNamed`,
  `TestErrorOfTheCLIIsShownWithItsText`. Verify: red, then green.

## 5. Installer

- [ ] 5.1 `TestInstallOffersTheEngineAdapters`, `TestUnknownEngineChoiceIsAskedAgain`,
  `TestInstallWritesTheAddressOfTheChosenEngine`, `TestInstallSwitchesAnInstallationToAnotherEngine`,
  `TestSameEngineInTheEnvironmentChangesNothing` brought to the new scenarios; `TestInstallSetsTheClaudeEngineUp`.
  Verify: red, then green.

## 6. Documents

- [ ] 6.1 D-6. Verify: `openspec validate --all --strict`, lint, the whole test suite and coverage pass.

## 7. Production

- [ ] 7.1 Run the scenario "Pipeline: production answers on its engine after the Claude engine". Verify: both of its
  statements hold.

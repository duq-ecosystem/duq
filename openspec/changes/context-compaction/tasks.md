# Tasks

Every code task is done test first: the scenario's test is written, seen failing for the reason the task names, then
made to pass.

## 1. Engine port

- [x] 1.1 Engine double: the summary of a session, `!summary`, `!usage <n>`, the summarising answer with
  `!unsummarisable` and `!blank` (D-5). Verify: all existing tests pass.
- [x] 1.2 `Request.Summary` (D-4) with the conformance tests `TestEngineGivesTheRuntimeTheSummary`,
  `TestEngineGivesTheRuntimeTheSummaryBeforeTheMessages`, `TestEngineWithoutASummaryGivesNone`,
  `TestEngineReportsTheUsageOfTheRuntime`; then the adapter. Verify: red, then green.

## 2. Compaction

- [x] 2.1 Configuration (D-2): `TestCoreRefusesToStartWithoutTheContextLimit`, `TestCoreRefusesAContextLimitOfZero`,
  `TestCoreRefusesANegativeNumberOfKeptTurns`,
  `TestInstallerAddsTheContextLimitsToAnExistingConfiguration`; `.env.example`, `compose.yaml`, every harness. Verify:
  red, then green; all tests pass.
- [x] 2.2 `TestContextUnderTheLimitIsNotCompacted`, `TestContextOverTheLimitIsCompacted`,
  `TestCompactionWithNothingOlderSummarisesEveryEarlierTurn`, `TestCompactionEventHoldsTheSummary`; then D-3. Verify:
  red, then green.
- [x] 2.3 `TestModelGetsTheLatestTurnsWordForWord`, `TestSummarisedMessagesStayInTheJournal`,
  `TestCompactedConversationSurvivesARestart`, `TestSecondCompactionSummarisesThePreviousSummary`. Verify: each is
  red before the part of D-3 it needs and green after.
- [x] 2.4 `TestFailedCompactionFailsTheTurn`, `TestEmptySummaryFailsTheTurn`. Verify: red, then green.

## 3. Deployment and documents

- [x] 3.1 `deploy/deploy.sh` and `.gitignore` (D-6); bring the tests of the deployment script to it. Verify: they
  pass; `sh -n` and `shellcheck` pass.
- [x] 3.2 Documents (D-7). Verify: `openspec validate --all --strict`, lint, the whole test suite and coverage pass.

## 4. Production

- [ ] 4.1 Run the scenario "Pipeline: production gets the context limits". Verify: both of its statements hold.

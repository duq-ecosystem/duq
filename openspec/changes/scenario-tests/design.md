## Context

Each scenario below is behaviour that already works; its test is a regression test and may pass on its first run. It
is shown to bite by breaking, for the run only, the line it guards.

## Goals / Non-Goals

**Goals:** a unit test beside the code for each scenario named in `proposal.md`.

**Non-Goals:** any change of working code, of a requirement or of a scenario.

## Decisions

### D-1: The tests, file by file

| Scenario | Test | File | Line that bites |
|---|---|---|---|
| `An empty answer still fails the turn`, `Engine reports an answer without text`, `Tool permission is rejected` (the owner's side) | `TestAnAnswerWithoutTextFailsItsTurnAndTheNextMessageIsAnswered`: an engine whose first answer is empty or white space; the owner receives `Turn failed: the engine returned no text.` and then the answer to `second` | `internal/agent/turns_test.go` (new) | the check of white space in `turns.call` |
| `Engine ends a call at the time limit` | `TestAStepThatOutlastsItsTimeLimitStopsTheRuntimeAndTheNextStepIsAnswered`: a step of `process.Kept` that never answers is `engine.ErrTimeout` and stops its runtime; the next step is answered by another runtime | `internal/engine/process/kept_test.go` | `k.Stop` given to `step.Timed` in `Kept.Run` |
| `Native engine names the model of the configuration` | `TestEveryEngineIsConfiguredWithTheModelTheTableNamesForTheLevelDefault`: for every registered adapter, `engineConfig` names the model of `models.json` at `default`; that the native adapter sends `Config.Model` is held by `TestTextOnlyRequestOmitsToolsAndMatchesLegacyJSON` | `cmd/duq/engine_test.go` | `models.Default` in `engineConfig` |
| `Engine takes user messages in a row` | `TestUserMessagesInARowAreEachGivenToAFreshSession`: `transcript.Prompt` of two user messages and no answer gives both texts in order; that the native adapter joins them into one user message is held by `TestNativeEngineReplaysToolHistory` | `internal/engine/transcript/transcript_test.go` | the tail loop of `transcript.Prompt` |
| `Engine rejects a permission request` | `TestACallAfterARejectedBuiltInToolIsAnsweredByTheSameRuntime`: two steps whose runtime asks for `run_command` are answered, the request denied twice, on one runtime; that the model's next answer is returned is the case `a_call_of_a_tool_when_none_was_offered_does_not_fail_the_step` of `enginetest.Contract` | `internal/engine/antigravity/antigravity_test.go` | the rejection of `runtime.RequestPermission` |
| `A second run of the pairing draws its link anew` | `TestASecondPairingAfterAnInterruptedOneDrawsItsLinkAnewOnTheSameTerminal`: on one terminal, a pairing interrupted at its wait, the line `duq: interrupted`, then a second pairing whose prompt, link and hint are the three rows under that line | `internal/install/screen/rerun_test.go` (new) | the drawing of the prompt, the link and the hint in `Styled.Pair` |
| `An interrupted sign-in leaves nothing behind` | `TestAnInterruptedSignInKeepsNothingAndAsksTheProviderNothing`: the sign-in loop over `native.Login` whose question is interrupted ends with the interruption, saves nothing and sends the provider no request | `internal/engine/native/native_test.go` | the return on the error of `Ask` in `native.Login` |

### D-2: The Claude CLI's permission

The Claude adapter starts its CLI with `--tools ""` and `-p`, and asks no permission of the adapter: no logic of this
repository rejects a request there, so `Engine rejects a permission request` on `claude` has no unit test and is
verified on production.

## Risks / Trade-offs

None: tests only.

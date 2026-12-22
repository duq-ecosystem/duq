## 1. Tests

Each task is one test of `design.md`, D-1, seen to fail with its line broken and to pass with it restored.

- [x] 1.1 `TestAnAnswerWithoutTextFailsItsTurnAndTheNextMessageIsAnswered` (`internal/agent/turns_test.go`)
- [x] 1.2 `TestAStepThatOutlastsItsTimeLimitStopsTheRuntimeAndTheNextStepIsAnswered`
      (`internal/engine/process/kept_test.go`)
- [x] 1.3 `TestEveryEngineIsConfiguredWithTheModelTheTableNamesForTheLevelDefault` (`cmd/duq/engine_test.go`)
- [x] 1.4 `TestUserMessagesInARowAreEachGivenToAFreshSession` (`internal/engine/transcript/transcript_test.go`)
- [x] 1.5 `TestACallAfterARejectedBuiltInToolIsAnsweredByTheSameRuntime`
      (`internal/engine/antigravity/antigravity_test.go`)
- [x] 1.6 `TestASecondPairingAfterAnInterruptedOneDrawsItsLinkAnewOnTheSameTerminal`
      (`internal/install/screen/rerun_test.go`)
- [x] 1.7 `TestAnInterruptedSignInKeepsNothingAndAsksTheProviderNothing` (`internal/engine/native/native_test.go`)

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`
- [x] 2.2 `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`

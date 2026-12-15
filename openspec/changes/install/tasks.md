# Tasks

Every code task is done test first: the scenario's test is written, seen failing for the reason the task names, then
made to pass.

## 1. Ports and doubles

- [ ] 1.1 Engine double: `login --status`, the signed-out answer of `acp`; sign every existing harness in (D-6).
  Verify: all existing tests pass.
- [ ] 1.2 Engine port: `ErrSignedOut`, `Adapter.SignedIn`, `Adapter.Setup` (D-4); conformance tests
  `TestSignedOutEngineRefusesTheStep`, `TestEngineSignedInBetweenStepsAnswers`; then the adapter. Verify: the two
  tests fail before the adapter change and pass after.
- [ ] 1.3 `duq login --status` with `TestLoginStatusOfASignedInRuntime`, `TestLoginStatusOfASignedOutRuntime`;
  `TestSignedOutEngineTellsTheOwnerHowToSignIn`. Verify: red, then green.
- [ ] 1.4 Channel port: `Owner()` with the conformance test `TestChannelNamesTheAddressOfItsOwner` (D-5). Verify:
  red, then green.

## 2. Greeting

- [ ] 2.1 `TestDuqGreetsItsOwnerAtTheFirstStart`, `TestDuqGreetsItsOwnerOnce`,
  `TestUndeliveredGreetingIsSentAtTheNextStart`; then the greeting in `internal/agent` (D-5). Bring the existing
  tests that count sent messages to the greeting. Verify: red, then green; all tests pass.

## 3. Installer

- [ ] 3.1 Add `embed.go` (D-2), the Docker and curl doubles (D-6), the linter rules for the root package and
  `internal/install`. Verify: `go build ./...`, the linter.
- [ ] 3.2 Configuration: `TestExistingConfigurationIsKept`, `TestValuesOfTheEnvironmentAreNotAsked`,
  `TestDatabasePasswordIsGenerated`, `TestConfigurationIsReadableByRootOnly`; then steps 1 and 2 of D-3 for the
  values that need no question. Verify: red, then green.
- [ ] 3.3 Bot and owner: `TestInstallAsksForTheBotTokenAndFindsTheOwner`, `TestInvalidBotTokenIsAskedAgain`,
  `TestDeclinedOwnerWaitsForTheNextSender`; then `telegram.FirstSender` and the questions. Verify: red, then green.
- [ ] 3.4 Engine: `TestInstallOffersTheEngineAdapters`, `TestUnknownEngineChoiceIsAskedAgain`,
  `TestInstallInstallsAMissingRuntime`, `TestInstalledRuntimeIsNotInstalledAgain`,
  `TestRuntimeInstallerThatLeavesNoExecutableFailsTheInstall`; then the code. Verify: red, then green.
- [ ] 3.5 Sign-in and start: `TestInstallSignsASignedOutEngineIn`, `TestSignedInEngineIsNotSignedInAgain`,
  `TestFailedSignInFailsTheInstall`, `TestInstallStartsTheStackAndTheNode`, `TestFailedStackStartFailsTheInstall`,
  `TestExtraArgumentAfterInstall`; then steps 3 to 6 of D-3. Verify: red, then green.

## 4. Script and pipeline

- [ ] 4.1 `install.sh` (D-1) with `TestInstallScriptRefusesAUserOtherThanRoot`,
  `TestInstallScriptRefusesAMachineWithoutDocker`, `TestInstallScriptAndExampleConfigurationNameOneImage`. Verify:
  red, then green.
- [ ] 4.2 `test/install` with `TestInstallScriptInstallsDuqOnACleanMachine` under the build tag `install`, and the
  pipeline steps of D-7. Verify: the test compiles with the tag; the pipeline run of the push is green and its log
  shows the install step before the push of `latest`.

## 5. Documents

- [ ] 5.1 `README.md`, `AGENTS.md`, `docs/architecture.md`, `docs/capabilities.md` (D-8). Verify: the README command
  equals the one in D-1.
- [ ] 5.2 Run every command of `AGENTS.md`, section Commands. Verify: all pass; coverage is at least 80 percent.

## 6. Production

- [ ] 6.1 Run the README command on the production server. Verify: it exits with 0; the owner has the greeting;
  `GET /health` answers with the revision.

## Decisions

The lists are the verdicts CUT of the full reading, `full-scan-2026-12-21/result1.md` … `result9.md` in the process
directory. The executor opens each named test, confirms it is what the reading says, deletes it with every helper,
type and import only it used, and stops and reports on a test that is the only cover of a scenario of
`openspec/specs/` (it is then kept and named in the report).

- **D-1** Constant or file text against its copy: `TestTheAdapterHasARuntime` (antigravity, claude),
  `TestTheAdapterHasNoRuntime`, `TestErrorsAreTheEightErrorsACallEndsWith`,
  `TestSummaryIsTheBlockOfAConversationsSummary`, `TestTheSystemTextNamesTheMarker`,
  `TestTheSystemTextNamesTheMarkOfACommand`, `TestTheSystemTextNamesToolsAndUnansweredApprovals`,
  `TestTheCommandIsNamedEngine`, `TestTheCommandsAreConnectConnectorsAndKey`,
  `TestTheStepOfTheDatabaseIsNamedDatabase` (with the type `titles`), `TestTheClosingLineIsTheChosenChannels`,
  `TestVersionIsTheFileWithoutItsNewline`, `TestNoLineOfTheNotesSignsTheEngineInInTheChat`,
  `TestVersionFileHoldsFourPartsAndANewline`, `TestTheVersionHasItsNotes`, `TestEveryNotesFileIsNamedByAVersion`.
- **D-2** Duplicates: `TestTheCoreReadsNoAddressOfABus`, `TestACommandOfTheOwnerEntersTheJournal`,
  `TestAMessageWithAnotherCommandEntersTheJournal`, `TestARequiredHeaderNotMarkedSecretIsAskedForToo`,
  `TestAKeptServerThatIsNotConnectedIsGoneOnWith`, `TestAFailedSaveLeavesNoTemporaryFile`,
  `TestAUsageWithoutCachedTokensReportsNone`, `TestPlainLinkIsOneLine`,
  `TestReplyPlacesToolPartsBetweenReasoningAndText` and its twins in `claude` and `native` (the port's own test
  stays).
- **D-3** Tests of a double, a library or nothing: `TestMemoryRecordsCallsAndArguments`,
  `TestACallWithoutAWatcherReportsNothing`, `TestTheSchemaHasNoTableOfCredentials`; the unreachable branch of
  `cmd/duq-node` `link_test.go` the reading names; the helper `contains` of the connectors' manager tests
  (`slices.Contains` in its place); the dead variable `first` of `native_test.go`.
- **D-4** Tests of the deployment: the file `test/compose/compose_test.go` whole, with what only it used; the four
  lines of `internal/install/engine_test.go` that test `deployCommand`. The sentence of `AGENTS.md` about
  `test/compose` is made to say what remains (the image and the installer on the real Docker Compose).
- **D-5** Code nothing calls: the packages `internal/memory` and `internal/tasks` and their row of `AGENTS.md` and
  of the linter's rules; `engine.Errors` (the test of `internal/engine/remote` walks the adapter's own table);
  `process.Exited` (its test calls `Err`); `ignore_only` of `proto/buf.yaml` (confirmed by `buf breaking` against
  the base); the row `tool-search` of `docs/capabilities.md` that repeats `tool-discovery`.
- **D-6** Kept, with the reason: `test/integration/engines_test.go` and the test that the migrations apply once
  (each is a scenario of `openspec/specs/test-pyramid`); the levels `cheap` and `strong` of the table of models
  (`A-22` names them).
- **D-7** A scenario that demands a test which shows nothing is itself the defect. Six tests were the only proof of
  such a scenario: `TestTheSchemaHasNoTableOfCredentials`, `TestTheClosingLineIsTheChosenChannels`,
  `TestNoLineOfTheNotesSignsTheEngineInInTheChat`, `TestTheVersionHasItsNotes`,
  `TestVersionFileHoldsFourPartsAndANewline`, `TestTheEdgeServesThePublicAddress`. They are deleted, and each
  requirement that held such a scenario is removed and added again under a new name without it (`secrets`,
  `channel-choice`, `version-greeting`, `foundation`, `install`). Where the fact is real it stays: a version without
  its notes, a file of notes not named by a version and a version of another form fail the step `Tests` through
  `NotesSince`, which `TestNotesSinceGivesTheNotesOfTheCurrentVersion` calls; the edge's profile stays a pipeline
  scenario of the installer, and the service `edge` is seen on the production installation. The form of `VERSION`
  no longer names its line end, which nothing checks. The copy of the lines of `0.0.0.0.md` leaves the spec. The
  helpers of the installer's tests move into `test/compose/install_test.go`, and `compose_test.go` is deleted.

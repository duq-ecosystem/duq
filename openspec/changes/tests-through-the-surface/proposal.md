## Why

Three tests ask a function the package does not export instead of the behaviour the package offers, so they hold
the form of the code and not what the owner observes:

- `internal/agent/silence_test.go`, `TestVisible`, calls `visible`;
- `internal/agent/live_test.go`, `TestPipelineTheDraftNeverShowsTheMarker`, calls `draftOf`;
- `internal/channel/telegram/draft_test.go`, `TestPipelineNoPrefixOfAnAnswerDraftsAnUnfinishedConstruct`, calls
  `richDraft` and `hardBreaks`.

A test of a function that is not exported fails when the function is renamed, joined with another or split, though
nothing the owner sees has changed, and it passes when the function is right and nothing calls it.

## What Changes

- The cases of `TestVisible` run a turn each: the engine answers, and the test reads what the channel was asked to
  send. The test is named by what it shows, `TestTheOwnerIsSentWhatIsVisibleOfAnAnswer`.
- The cases of `TestPipelineTheDraftNeverShowsTheMarker` run a turn each: the engine reports the answer as it stands,
  and the test reads the draft the channel was asked to show.
- `TestPipelineNoPrefixOfAnAnswerDraftsAnUnfinishedConstruct` reads the draft `Draft` sends to Telegram and the
  message `Send` sends, as the other tests of the file do.

No working code changes. No requirement is added, changed or removed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes.

## Impact

- Tests: `internal/agent/silence_test.go`, `internal/agent/live_test.go`,
  `internal/channel/telegram/draft_test.go`.
- Nothing is stored. No dependency, process, table or mechanism is added.

## Deliberately absent

- `cmd/duq/outside_test.go` keeps asking `public()`, the control of the dialer, alone: a dial opens a network
  connection, which a unit test never does, and the program exports nothing.
- `TestTenRefusedKeysAreAskedTenTimes` of `internal/engine/native` stays: it is the test of the scenario
  `Pipeline: Ten refused keys are asked ten times` of `signin-retry`, through `native.Login`.
- The lines of `.env` are still read by the tests of `internal/install`, `test/compose` and `test/integration`, each
  in its own words: the one rule of a line is `variable` of `internal/install/config.go`, which is not exported.

# Tasks

Every code task is done test first: the scenario's test is written, seen failing for the reason the task names, then
made to pass. `go build ./...` and the linter pass after every group.

## 1. Documents

- [x] 1.1 Replace `docs/architecture.md` with the text of design D-1 (processes, connections, rules A-1 to A-21,
  stack, open questions: none). Verify: the file holds every rule ID of D-1 and no rule of the old text that D-1
  dropped.
- [x] 1.2 Bring `docs/capabilities.md` to design D-14. Verify: the rows named there are added, changed and removed.
- [x] 1.3 Update `AGENTS.md`: the repository table to design D-2, the setup-step boundary to D-11, the rule
  references. Verify: every path in the table exists at the end of the change.

## 2. Values, ports and the linter

- [x] 2.1 Add `internal/dialog` (D-3). Verify: `go build ./...`.
- [x] 2.2 Declare the ports of D-4, D-6, D-7, D-8, D-9 in `internal/engine`, `internal/channel`,
  `internal/journal`, `internal/inbox`, `internal/memory`, `internal/tools`, `internal/tasks`. Verify:
  `go build ./...`.
- [x] 2.3 Rewrite the `depguard` rules to A-3 and add `interfacebloat`, `cyclop`, `gocognit`, `funlen`,
  `gochecknoglobals` with the limits of D-13. Verify: the linter passes on the finished change, and reports an
  import of `internal/journal/postgres` placed temporarily in `internal/agent`.

## 3. Doubles

- [x] 3.1 Engine double: `login`, the agent file, the history block, the usage, `!system`, `!tools`, `!account`
  (D-12). Verify: the conformance tests of group 4 fail against the old adapter and pass against the new one.
- [x] 3.2 Telegram double: one failing `sendMessage` on request (D-12). Verify: `TestUnsentAnswerIsSentBeforeTheNextTurn`
  uses it.

## 4. Engine

- [x] 4.1 Rewrite the engine conformance suite to the scenarios of the requirement "Every engine adapter passes one
  conformance suite" of the `architecture` delta, one test per scenario, against `engine.Engine` only. Verify: each
  test fails to compile or fails before 4.2.
- [x] 4.2 Rewrite `internal/engine/antigravity` to D-5 and `internal/engine/registry` to D-4. Verify: the suite passes.

## 5. Journal and inbox

- [x] 5.1 Add migration `0002_events.sql` (D-7) and `internal/journal/postgres`. Verify:
  `TestCoreMigratesAnEmptyDatabase` with its new assertions.
- [x] 5.2 Add `proto/duq/inbox/v1/input.proto`, delete `proto/duq/node/v1/turn.proto`, name it in `buf.yaml`
  (D-11), regenerate. Verify: `buf lint`, `buf generate` leaves no difference, `buf breaking` against the base
  commit passes.
- [x] 5.3 Add `internal/inbox/jetstream` (D-8); remove the turn subjects and `TurnStream` from `internal/bus`.
  Verify: the tests of group 7 for the inbox.

## 6. Channel

- [x] 6.1 Add the channel conformance suite with its Telegram harness (D-13), one test per scenario of the
  requirement "Every channel adapter passes one conformance suite". Verify: the tests fail before 6.2.
- [x] 6.2 Move `internal/telegram` to `internal/channel/telegram` behind `channel.Channel` (D-6). Verify: the suite
  passes; `TestLongAnswerIsSplitAtALineBreak` and `TestLongLineIsSplitAtTheLimit` pass.

## 7. Application and core

- [x] 7.1 Write the end-to-end tests of the `architecture` delta: `TestAnsweredTurnIsRecorded`,
  `TestFailedTurnIsRecorded`, `TestEventsHoldTheMessagesOfATurn`, `TestInputPublishedTwiceIsRecordedOnce`,
  `TestUndecodableInputIsDropped`, `TestInputForAnUnknownChannelIsDropped`, `TestModelIsToldTheSystemText`,
  `TestModelIsOfferedNoTools`. Verify: each fails before 7.3.
- [x] 7.2 Bring the end-to-end tests of `telegram-text-turn` to its delta: change the harness to a core with its own
  engine and no node; add `TestUnknownEngineName` and `TestEngineDirectoryIsRelative` for the core,
  `TestUnsentAnswerIsSentBeforeTheNextTurn`, `TestConversationSurvivesALostRuntimeSession`,
  `TestCoreRestartFailsTheRunningTurn`; rewrite `TestUpdateReceivedBeforeAStopIsAnsweredAfterTheStart`; delete the
  tests of the removed requirements and scenarios. Verify: the new and rewritten tests fail before 7.3.
- [x] 7.3 Add `internal/agent` (D-10) with `system.md`; wire it in the core with the new configuration
  (D-11); remove `internal/turns`, `internal/node/turns.go` and the engine configuration of the node. Verify: all
  tests of 7.1 and 7.2 pass; `go test -race -count=1 -p 1 ./...` passes.
- [x] 7.4 Add `duq login` (D-11) with `TestLoginSignsTheRuntimeIn`, `TestLoginReportsAMissingRuntime`,
  `TestExtraArgumentAfterLogin`. Verify: the three tests fail before the command exists and pass after.

## 8. Stack

- [x] 8.1 Change `Dockerfile`, `compose.yaml`, `.env.example` to D-11; bring `TestStackStartsFromTheExampleConfiguration`
  to its delta and add `TestStackRefusesAMissingRuntime`. Verify: `go test ./test/compose/...` passes.
- [x] 8.2 Update `README.md` to D-11. Verify: a reader can follow it from an empty server to an answered message.

## 9. Checks

- [x] 9.1 Add `test/spec/scenarios_test.go` (D-13). Verify: it fails while a scenario of this change has no test
  and passes on the finished change.
- [x] 9.2 Run every command of `AGENTS.md`, section Commands. Verify: all pass; coverage is at least 80 percent.

## 10. Repository

- [x] 10.1 Rename the adapter package to `internal/engine/antigravity`, its registered name to `antigravity`, and
  its double to `test/doubles/antigravity`; set `DUQ_ENGINE=antigravity` in `.env.example`. Verify: no path or
  package named `agy` remains except the name of the vendor's executable; all tests pass.
- [x] 10.2 Move `internal/core` into `cmd/duq` and `internal/node` into `cmd/duq-node` (D-2), and bring the
  `depguard` rules and the linter's `main.go` exclusions to it. Verify: `internal/core` and `internal/node` do not
  exist; the linter and all tests pass; coverage is at least 80 percent.
- [x] 10.3 Move `test/e2e/fakesystemctl` to `test/doubles/systemctl`. Verify: the install tests pass.
- [x] 10.4 Stop tracking `.agents/skills/`, `.claude/skills/`, `openspec/changes/archive/` and
  `openspec/specs/.gitkeep` with `git rm --cached` (the files stay on disk), add the three directories to
  `.gitignore`, and put the command of D-15 into `AGENTS.md`. Verify: `git ls-files` lists none of them;
  `openspec validate --all --strict` passes.
- [x] 10.5 Run every command of `AGENTS.md`, section Commands, again. Verify: all pass.

## 11. Production

- [ ] 11.1 Carry out the migration plan of the design, steps 1 to 4. Verify: the deployment job is green and the stream
  `DUQ_TURNS` no longer exists.
- [ ] 11.2 Run the scenario "Pipeline: production answers through the core's engine". Verify: each of its four
  outcomes is observed in the owner's chat and in the production journal.

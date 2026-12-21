## Decisions

Each is a finding of `full-scan-2026-12-21/result2.md` (numbers 30-47) and `result3.md` (numbers 1-26) in the
process directory; the executor reads the finding and the place whole, and stops and reports when a place is not
as described. The order is the order below: the doubles and the tests first, so that the code is then changed
under tests that run it.

Tests:

- **D-1** `internal/channel/channeltest`: one recording channel in memory whose `Receive` hands the test's
  messages, presses and choices to the callback, with the optional interfaces (approvals, choices, drafts) switched
  on by the test and a switch that makes every call fail. `internal/engine/enginetest`: a recording engine with a
  step function, and the doubles of `engine.Dialogue` and `engine.Credentials`. `internal/command/commandtest`: a
  recording command. Each is imported by tests only (a rule of the linter). `plainChannel`, `approvalChannel`,
  `stepEngine`, `probe`, `choiceChannel`, `refusingChannel`, `drafts`, and the engine doubles of `cmd/duq` and
  `internal/engine/remote` and of `internal/engine/native`'s tests are deleted in their favour.
- **D-2** Every test of `internal/agent` runs the agent: `Run` under `testing/synctest`, messages through the
  channel double, assertions on the journal and on what the channel was sent. The helpers `take` and `start`, and
  every use of `a.intake`, `a.turns`, `a.ledger`, `a.greeter`, `a.greeting` in a test are deleted. A test that
  asserted a private field asserts what follows from it.
- **D-3** One helper builds the agent's parts with defaults; a test changes the field it is about. One function
  pairs the owner. `textOf` gives way to `dialog.TextMessage`. The duplicates the reading names are merged: the
  three tests of an approval that is no longer open become one table; the two `TestPipeline…NotBuiltWithout…`
  become one table over every required part; the stranger tests become two (the stranger is sent the reply and the
  journal is empty; a failed send is returned).
- **D-4** `TestRestartAfterTurnStartedAndToolExecutedUsesStoredResult` and the flag `turn.contextAdded` with its
  two extra calls are deleted if the production journal holds no approval turn whose `turn.started` precedes its
  `approval.decided`; the lead checks the journal and tells the executor before this decision is done. Until then
  it is left.
- **D-5** Names and places: tests are named by what they show, in one style; `connect.go` is `tell.go`; the test of
  `tool_call` through the gate lies beside `internal/discovery` on `approval.NewGate`; the compaction test lies
  with the compaction tests; `TestPendingApprovalNeverExpiresOverTime` loses the check of the fake clock.

Code of `internal/agent`:

- **D-6** A leaf returns its error. The runner alone turns an error after the context ended into a stop. The two
  places that must not record a stop as a failed turn keep their check. No `//nolint:nilerr` remains but there.
  `decide` and `closeUnanswered` return `error`; `prepare` keeps a `bool` that means the approval is no longer
  open. One method writes a failed turn.
- **D-7** `approval.go` keeps the part `approvals`. The events' data and their fold go to `events.go`; what the
  model sees of a turn goes to the context assembly. `prepare` is three named steps. The ledger offers methods
  (`approval(id)`, `pending()`, the lost session of a started turn), and no part reads `ledger.state` fields.
- **D-8** The table of the kinds of an input keeps the fold's functions; the step that precedes a turn (`before`)
  is a table of `turns`. Every kind names its functions; no nil that means "as a message".
- **D-9** `New` refuses a default channel that cannot show approvals. The place of the owner is a value `Start`
  returns to the parts, not a shared pointer filled later; `Tell` before `Start` is an error.
- **D-10** `intake`: whether the sender is the owner is computed once; the words of a command are cut where its
  name is cut, the port `channel.Inbound` carrying them, so that no index can panic.
- **D-11** `turns`: the identifier of an approval is made by `approvals`; the draft is closed once and
  `drafter.once` is gone; `compact` takes one context; `runEngineStep` builds its events in a function of its own.
- **D-12** Kept, with the reason: the hand-written start of the parts (three goroutines and the first error; the
  library would be a new direct dependency for twenty lines); `owner.greeted` (a requirement of the spec
  `version-greeting`); the form of the unknown-kind error (a spec's literal).

`internal/api`:

- **D-13** `api.Core(log, ping, revision, nodes) http.Handler` builds the mux of `GET /health` and
  `GET /nodes/{name}` and wraps it with the request identifier, as `Public` does; `cmd/duq` mounts nothing by
  path, and the tests of the lookup use that handler. The recorder logs a failed write and offers `Unwrap`; the
  panic of `requestID` is gone. The identifier is `rand.Text()`.
- **D-14** `SignIns.Refuse(state, code) (reason string, known bool)`. A failed write of a page is logged as a
  failed write of JSON is. The lookup is a closure; its parameter does not shadow the package; another failure of
  the port is answered 500 without the raw error text.
- **D-15** Tests of `internal/api`: no `assertError`; one table of the four error answers; the callback's cases are
  named subtests of a test named by the behaviour.

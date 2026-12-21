## 1. Gaps the code must close

Each task is done in the change that owns the files (named in `design.md`), or in a change of its own when none
does; it is ticked here when `master` has the stated shape.

- [x] 1.1 G-1: `agent.New` refuses a default channel without approvals; the owner's place is a value `Start` gives the parts; `Tell` before `Start` fails with `agent: not started`
- [x] 1.2 G-2: only `Run` turns an ended context into a stop; one method writes a failed turn
- [x] 1.3 G-3: `events.go` holds every event's stored form and fold; the new `context.go` holds what the model is given; no part but the ledger reads the fold's state
- [x] 1.4 G-4: the intake decides the owner once and takes a command's words from `channel.Inbound.Words`
- [x] 1.5 G-5: the approvals name an approval; the drafter is closed once
- [x] 1.6 G-6: `connect.go` is `tell.go`
- [x] 1.7 G-7: the summary's block and the rule of a reply without text are the application's
- [x] 1.8 G-8: the linter's rule of `internal/agent` allows exactly the packages the spec names
- [x] 1.9 G-9: `internal/approval` freezes arguments by `tools.Arguments`, tells a card's error from its refusal, calls `panic` nowhere, and `Pending` carries no JSON names
- [x] 1.10 G-10: `enginecommand.New` returns `*Command` and keeps a copy of the names
- [x] 1.11 G-11: `internal/command/commandtest` exists with its rule of the linter
- [x] 1.12 G-12: the ledger builds the events of a step from their typed data in one place
- [ ] 1.13 G-13: the working code of `internal/agent` is at most 1 000 lines, of `internal/approval` 80 (not reached: the real numbers and the reasons are in `design.md`, Budget)
- [ ] 1.14 G-14: the tests of `internal/agent` are at most 930 lines, of `internal/approval` 80, of `enginecommand` 53, and run the code through what it offers (not reached: the real numbers and the reasons are in `design.md`, Budget)
- [ ] 1.15 G-15: the rows of `AGENTS.md` for `internal/agent`, `internal/approval` and `internal/command` name the files and functions of the spec

## 2. Archive

- [ ] 2.1 Archive `structure-agent` after `textless-intake`, `telegram-markdown`, `dead-weight` and `event-records`, so that their deltas of `telegram-text-turn`, `live-answer` and `version-greeting` are in `openspec/specs/` first; `openspec validate --all --strict`

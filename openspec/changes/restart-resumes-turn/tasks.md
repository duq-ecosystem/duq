## 1. Tests

- [x] 1.1 `Start` with a journal that holds an `input.received` and its `turn.started`: appends nothing for the turn,
      the turn is the first open turn, started and not finished (D-1); fails before the code
- [x] 1.2 The same journal with an earlier `model.replied` that carries a session: `state.session` is empty after
      `Start` (D-2); fails before the code
- [x] 1.3 `TestAnInputAppendedBeforeAStopIsTheNextTurnAfterTheStart` passes unchanged (regression)

## 2. Code

- [x] 2.1 `internal/agent/agent.go`: `Start` without the loop, the second `refresh` and `restarted`; the session
      cleared for an interrupted turn; the comments of `Start` and `step` (D-1, D-2)
- [x] 2.2 `internal/version/VERSION` holds `0.0.0.2`; `internal/version/notes/0.0.0.2.md` (D-4)
- [x] 2.3 `openspec/changes/live-answer`: the scenario `Restart in the middle of an answer` expects the answer, once,
      and no part of the half-written answer beside it; the sentence of design D-7 about a restart
- [x] 2.4 `docs/capabilities.md`: the row of `restart-resumes-turn`; `AGENTS.md` if a row names the removed behaviour

## 3. Checks

- [x] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [x] 3.2 Pull request, `ci` green on its head commit, merged by rebase; the release `0.0.0.2` published

## 4. Production (by a person in the real Telegram)

- [x] 4.1 `Core restart runs the interrupted turn again`, with the journal read after it
- [x] 4.2 `Update received before a stop is answered after the start`
- [x] 4.3 `Restart in the middle of an answer` of `live-answer`

## Workflow follow-up

- Archive after `input-types`, which modifies the same requirement of `telegram-text-turn` before it.

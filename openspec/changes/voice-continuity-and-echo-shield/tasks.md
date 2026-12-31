## 1. Go Core: Gap-Free Talker Memory, Inline Journal Lookback, and Grounded Talker Persona

- [x] 1.1 Update `internal/agent/events.go` and `internal/agent/ledger.go` to track `summaryThrough` on `thread`, retain all uncompacted interactive `main` turns after `summaryThrough` (up to `100` turns) plus `>= 30` turns across compactions, filter out silent autonomous `NO_REPLY` turns and literal `NO_REPLY` assistant texts, and mark interrupted spoken assistant replies with `[interrupted mid-speech]`.
- [x] 1.2 Update `internal/voice/brain/brain.go` and `cmd/duq/core.go` to raise `maxTalkerHistoryMessages` to `160` with `20`-message chunk-aligned prefix trimming (`trimTalkerTail`) and wire optional read-only `Journal` (`agent.NewLookback`) directly into `Brain.talkerTools` without marking `journal` calls delegated.
- [x] 1.3 Update `internal/persona/talker.md` (keeping `Compiled.Talker <= 1200` UTF-8 bytes) to allow longer spoken output when explicitly requested (stories, explanations, barge-in tests), honor `[interrupted mid-speech]` markers, and require `journal`, `ui_task`, or `ask_agent` instead of guessing.
- [x] 1.4 Add and update Go unit/pipeline tests in `internal/agent/voice_test.go`, `internal/voice/brain/brain_test.go`, `internal/persona/persona_test.go`, and `cmd/duq/telemetry_wiring_test.go`.

## 2. Python Speech Service (`duq-voice`): Self-Echo & False-Barge-In Shield

- [x] 2.1 Update `voice/src/duq_voice/session.py` to apply the active-clause STT echo double-gate (`_is_echo_or_empty`) for barge-in scores `< 0.38`, extend post-playback `_echo_guard_until_ms` to `unacked_ms + 1800.0` (`1500.0 ms` post-ack) while clearing `_utt_preroll`, raise post-playback full-echo suppression to `verify_score < 0.42`, and strip leading echoed TTS suffix clauses (`_strip_leading_echo_prefix`) from mixed owner utterances.
- [x] 2.2 Add and update pytest pipeline tests in `voice/tests/test_session.py` covering `< 0.38` Piper self-barge-in suppression vs owner double-talk interruption, `1800/1500 ms` post-playback echo guard, `< 0.42` full-echo drop, and leading echo-clause stripping.

## 3. Verification, CI/CD, and Live Production Check

- [x] 3.1 Run `openspec validate --all --strict`, `go test -race ./...`, `golangci-lint run`, `pytest` + `ruff` + `mypy` in `voice/`, and `test/specs`.
- [x] 3.2 Open PR, verify all CI jobs pass under the strict 3-minute rule (recording before/after CI times), merge to `master`, verify deploy `< 3 min`, and run live production verification.

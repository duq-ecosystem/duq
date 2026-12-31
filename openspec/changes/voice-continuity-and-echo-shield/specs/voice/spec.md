## MODIFIED Requirements

### Requirement: Clean talker dialogue window, strict talk-before-task chronology, and accurate barge-in played_text

`Agent` SHALL keep `TalkerMessages` covering all uncompacted interactive `main` turns after `context.compacted` `Through` (`<= 100` turns) and `>= 30` turns across compactions, omitting `signal`, `trigger`, silent autonomous `NO_REPLY` turns, literal `NO_REPLY`, and tool parts, marking interrupted replies with `[interrupted mid-speech]`, and deduplicating `pendingTalks`. `Brain` SHALL commit `talk` before enqueuing `task`, and `BareVoiceSession` SHALL latch `played_text_for_ack()` on barge-in.

#### Scenario: Pipeline: Talker commits talk turn before ask_agent enqueues background task
- **GIVEN** `internal/voice/brain` handling a voice utterance that triggers `ask_agent`
- **WHEN** `CheapEngine.Step` returns the acknowledgment and delegated request
- **THEN** `CommitTalk` runs before `EnqueueTask`, recording `kind="talk"` before `kind="task"` in the journal

#### Scenario: Pipeline: Barge-in latches played_text before advancing ack_down_seq
- **GIVEN** a `BareVoiceSession` playing a multi-clause reply where only the first clause's `AudioDown.seq` has been acked
- **WHEN** `_commit_barge_in` interrupts playback and clears unplayed buffers
- **THEN** `play_text` reports only the acked clause as `played_text`

#### Scenario: Pipeline: TalkerMessages retains all uncompacted interactive turns beyond 30, drops silent notices, and marks interrupted speech
- **GIVEN** an `Agent` that compacted through an early turn and subsequently recorded `45` interactive turns (including an interrupted `CommitTalk` reply) interspersed with silent `kindNotice` (`NO_REPLY`), `kindSignal`, and `kindTrigger` turns, followed later by a second compaction
- **WHEN** `Agent.Snapshot().TalkerMessages` is inspected before and after the second compaction
- **THEN** before the second compaction `TalkerMessages` holds all `45` uncompacted interactive turns without a gap after `Summary`, omits every silent `kindNotice`, `kindSignal`, `kindTrigger`, and literal `NO_REPLY`, suffixes the interrupted spoken assistant reply with `[interrupted mid-speech]`, and after the second compaction trims cleanly back to `30` turns

### Requirement: Dual-loop voice plane with bounded sliding window, warm session reuse, and direct UI execution
`internal/voice/brain` SHALL bound live talker history to `<= 160` messages (`20`-message chunk-aligned trimming) plus `Summary`, reuse a warm per-node `CheapEngine` `Session` across 3 `models.Cheap` slots (`"cheap"`, `"cheap-2"`, `"cheap-3"`), and offer optional read-only `journal` (`Config.Journal`) inline. When `Config.UITask` is set, `Brain` SHALL run `ui_task` in parallel with spoken acknowledgement, cancel on `hang_up`, and announce completion via `Speech.Converse` and `CommitTalk`.

#### Scenario: Pipeline: Voice brain executes direct ui_task in parallel with spoken acknowledgement and announces outcome
- **GIVEN** `internal/voice/brain` configured with `CheapEngine`, `Speech`, `CommitTalk`, `EnqueueTask`, and `UITask`
- **WHEN** a voice utterance on `"laptop"` invokes `ui_task(goal="Compute 144 * 25 in calculator", domain="screen")` with spoken acknowledgement `"Считаю в калькуляторе."`
- **THEN** `Brain` immediately emits `BrainCommand` speaking `"Считаю в калькуляторе."` without waiting for `UITask` or calling `EnqueueTask`, executes `UITask` concurrently pinned to `"laptop"`, and upon `UITask` completion commits the UI outcome via `CommitTalk` and speaks the concise answer on `"laptop"` via `Speech.Converse`

#### Scenario: Pipeline: Voice brain aligns history trimming to 20-message cache chunks and executes read-only journal inline
- **GIVEN** `internal/voice/brain` configured with `CheapEngine`, `Journal`, `CommitTalk`, and `EnqueueTask`, and a `Snapshot` holding `164` `TalkerMessages` expanding across subsequent turns
- **WHEN** a voice utterance queries older turn history via the `journal` tool and finishes playback
- **THEN** `Brain` trims the `164`-message history on a `20`-message chunk boundary (`144` historical messages + `1` current message = `145`, preserving an identical prefix across consecutive turns up to `160`), executes `journal` synchronously inside `CheapEngine.Step` without calling `EnqueueTask` or marking the turn delegated, and commits the spoken answer on `playback_finished`

### Requirement: Rolling-window double-talk barge-in without playback holds and protected Thinking HUD
`BareVoiceSession` SHALL play TTS without `CONTROL_HOLD` or `CONTROL_RESUME` pauses, clear uncommitted `_utt_pcm` at `play_text` start, evaluate barge-in over a rolling `_speech_pcm` window using `verify_barge_in` (evicting `< 0.08` non-owner prefixes without mic lockout, and filtering active-clause TTS echo on `< 0.38` scores while allowing non-echo owner speech), carry `_utt_barge_verified` into `_finalize_utterance`, and protect `HUD_PHASE_THINKING` from unverified noise.

#### Scenario: Pipeline: Rolling double-talk barge-in skips playback holds and preserves Thinking HUD
- **GIVEN** `SherpaSpeakerVerifier`, `_LazySpeechRuntime`, `StreamHub`, and `BareVoiceSession` with an enrolled owner voiceprint
- **WHEN** stale pre-playback noise precedes `play_text`, double-talk speech grows across 400 ms (`12800` B) initial and 160 ms (`+8`-frame) rolling probes running `verify_barge_in` and STT concurrently until barge-in commits, the post-barge-in utterance finalizes, and background noise or a silent `BrainCommand` arrives during `HUD_PHASE_THINKING`
- **THEN** `play_text` clears stale `_utt_pcm` and emits zero `CONTROL_HOLD`/`CONTROL_RESUME` frames, rolling barge-in suppresses `< 0.38` active-clause TTS echo while committing genuine owner speech once double-talk similarity reaches `barge_threshold` and carries `_utt_barge_verified` through `_finalize_utterance`, unverified noise during `_thinking` neither emits `HUD_PHASE_LISTENING` nor `"Voice filtered (speaker mismatch)"`, and a silent non-status `BrainCommand` clears `_thinking` to `HUD_PHASE_IDLE`

### Requirement: Adaptive barge-in RMS guard, preroll-free speaker verification, and 0.55 near-field isolation
`Settings.from_env` SHALL default `DUQ_VOICE_SPEECH_MIN_RMS=350.0` and `DUQ_VOICE_BARGE_IN_MIN_RMS=550.0`. `pkg/node` SHALL buffer 65 wake preroll frames (`1.3 s`). `SherpaSpeakerVerifier` SHALL adapt `_adapted` at `>= 0.35` (`1.5 s`) and verify `>= 9600` B clips. `BareVoiceSession` SHALL guard `1800/1500 ms` drain tails (clearing `_utt_preroll`) against `< 0.42` self-echo and leading echoed clauses, gate barge-in at `min(1150.0, 0.12 * _owner_rms_ema)`, and ring idle nodes on `start_converse`.

#### Scenario: Pipeline: Adaptive barge-in guard and post-onset speaker check reject background video
- **GIVEN** `BareVoiceSession`, `StreamHub`, and `SherpaSpeakerVerifier` with `barge_in_min_rms=900.0`, `speech_min_rms=450.0`, and an enrolled owner voiceprint
- **WHEN** a verified owner utterance calibrates `_owner_rms_ema`, background video plays during `play_text`, Piper TTS self-echo (`score < 0.38` during playback and `score < 0.42` or leading echo prefix during the `1500 ms` post-ack drain) arrives, the owner interrupts across loud onset and unstressed sustain syllables, a short foreign blip (`"Okay."` / `"Oh."`) arrives on an unconfirmed wake-word turn, and `start_converse` is invoked on an idle (`!in_call`) node
- **THEN** onset/sustain hysteresis and `< 0.38` active-clause STT filtering block background video and Piper self-barge-in while preserving owner barge-in, post-playback `< 0.42` full TTS echo is dropped and leading echoed clauses (`"Проверить. Говорю, отключайся давай."` -> `"Говорю, отключайся давай."`) are stripped cleanly, unconfirmed wake-word short blips and breath fillers are rejected without opening a confirmed call, and `start_converse` on an idle node rings via `CONTROL_RING` until `call_accepted`

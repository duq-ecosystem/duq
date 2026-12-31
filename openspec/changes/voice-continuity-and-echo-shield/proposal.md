## Why

Live production voice sessions on `node/laptop` (`events` `9605..9839`) exposed three compounding failures that make Duq sound amnesiac, self-interrupting, and brittle during multi-turn spoken conversations:

1. **Conversation memory blackout between `Summary` and the last 4 turns**:
   - `internal/voice/brain` capped `maxTalkerHistoryMessages = 8` (only 4 user/assistant exchanges), while primary background compaction (`75%` of `1,000,000`-token `RequestBytes`) only runs after hundreds of turns. Every interactive turn older than the latest 4 exchanges and newer than the last `context.compacted` `Summary` fell into an invisible memory gap — causing Duq to answer *"Ты помнишь, на чём мы остановились?"* with yesterday's compacted *The Sims 4* summary instead of the conversation from minutes or an hour earlier.
   - Sliding an 8-message tail by 2 messages on every turn shifted the `<conversation_history>` prefix right after `<conversation_summary>`, invalidating prompt-cache prefixes (`cache_read_input_tokens = 0`) whenever a warm session reset.
   - `internal/agent` (`events.go`) admitted silent autonomous `kindNotice` (`[token watchdog]` -> `NO_REPLY`) and `kindVersion` turns into `talkerTurns`, included literal `NO_REPLY` assistant texts, dropped `repliedData.Interrupted` when building `TalkerMessages` (leaving the model blind to whether its previous spoken reply finished or was interrupted mid-speech), and gave `VoiceService.Brain` no direct read-only `journal` tool to inspect older turn history without an asynchronous `ask_agent` round-trip.

2. **Self-barge-in and post-playback self-echo feedback loop in `duq-voice`**:
   - Because `duq-node` writes `1.2 s` of prebuffered/credited 20 ms PCM frames into `pw-play`'s OS pipe buffer ahead of physical speaker output, `ack_down_seq` reaches `sent_seq` while `0.8–1.5 s` of TTS audio is still draining through `pw-play --latency 160ms`, speakers, and room acoustics. Tightening `_echo_guard_until_ms` to `650 ms` post-ack expired *before* Duq's own sentence finished playing out of the laptop speakers, and residual pre-completion frames remained in `_utt_preroll`.
   - On live hardware, male Russian Piper TTS bleed scored `0.201–0.354` cosine similarity against the adapted owner voiceprint — exceeding both the `< 0.20` STT double-gate ceiling in `_evaluate_barge_in` (triggering false self-interruptions mid-sentence and aborting `end_call` farewells) and the `< 0.25` echo-filter ceiling in `_finalize_utterance` (transcribing Duq's own trailing words as new user utterances, or prepending Duq's trailing clause onto the owner's next sentence).

3. **Over-constrained `Compiled.Talker` instructions**:
   - Hardcoding `"1-2 short TTS sentences"` without an exception for explicit owner requests (stories, explanations, or barge-in tests) caused robotic two-sentence meta-replies, and `Compiled.Talker` did not instruct the model to treat `[interrupted mid-speech]` markers and the direct read-only `journal` tool as ground truth before claiming what happened earlier.

## What Changes

- **Gap-free `TalkerMessages` in `internal/agent`**:
  - Track `summaryThrough` on `thread` from `context.compacted` (`d.Through`) and tag each `talkerTurns` entry with its turn `seq`.
  - Retain all interactive `main` turns with `seq > summaryThrough` (up to `100` uncompacted turns / `200` messages) *plus* at least `talkerKeepTurns` (`30` turns) across compaction boundaries so zero interactive turns disappear between `Summary` and the active voice turn.
  - Exclude silent autonomous turns (`kinds[kind].autonomous` whose reply has no `visible` text, such as `[token watchdog]` `NO_REPLY` notices), omit literal `NO_REPLY` assistant texts from `TalkerMessages`, and append ` [interrupted mid-speech]` to interrupted spoken assistant messages in `TalkerMessages`.
- **Cache-aligned `160`-message window and direct read-only `journal` tool in `internal/voice/brain` and `cmd/duq`**:
  - Raise `maxTalkerHistoryMessages` from `8` to `160` (`80` interactive turns) with `20`-message chunk-aligned prefix trimming (`trimTalkerTail`) so prompt-cache prefixes remain byte-identical across consecutive turns even when a fresh session opens, while `fitRequest` still trims oldest turns dynamically whenever `Fits` requires it.
  - Wire optional read-only `Journal *tools.Tool` (`agent.NewLookback`) into `voicebrain.Config` (`cmd/duq/core.go`) and expose `journal` in `talkerTools` so live voice turns can verify older pre-window or pre-compaction turns in milliseconds without guessing or spawning an asynchronous `ask_agent` turn.
- **Self-echo and false-barge-in shield in `voice/src/duq_voice/session.py`**:
  - Widen the barge-in STT active-clause echo double-gate (`_is_echo_or_empty`) from `score < 0.20` to `score < 0.38` so `0.20–0.35` Piper TTS bleed echoing Duq's active text never interrupts playback or aborts `end_call`, while genuine owner barge-in (either `score >= 0.38` or non-echo speech at `score >= barge_threshold`) still interrupts immediately.
  - Extend post-playback `_echo_guard_until_ms` to `unacked_ms + 1800.0` (tightened to `1500.0 ms` post-ack) and clear `_utt_preroll` on clean playback completion so `pw-play` pipe/speaker drain tails remain guarded.
  - Raise post-playback / barge-in full-utterance echo suppression ceiling in `_finalize_utterance` from `verify_score < 0.25` to `verify_score < 0.42`, and strip leading echoed sentence prefixes (`_strip_leading_echo_prefix`) when an utterance begins with a verbatim tail of `_utt_echo_text` followed by genuine owner speech.
- **Grounded, responsive `Compiled.Talker` contour in `internal/persona/talker.md`**:
  - Within `MaxTalkerBytes` (`<= 1200` UTF-8 bytes), instruct Duq to default to 1-2 short spoken sentences while speaking longer when explicitly asked (stories, explanations, barge-in tests), honor `[interrupted mid-speech]` history markers, query `journal` for older turns beyond visible history, and use `ui_task` or `ask_agent` rather than guessing live state.

## Capabilities

### Modified Capabilities
- `voice`: Gap-free uncompacted `TalkerMessages` retention with silent-notice filtering and `[interrupted mid-speech]` markers, `160`-message chunk-aligned `Brain` history window with direct read-only `journal` lookback tool, `< 0.38` barge-in STT echo double-gate, `1800/1500 ms` post-playback echo guard with `< 0.42` full-echo drop and leading echo-clause stripping.
- `persona`: Grounded `Compiled.Talker` instructions (`<= 1200` bytes) covering adaptive spoken length on explicit owner requests, `[interrupted mid-speech]` awareness, and direct `journal` lookback before `ui_task`/`ask_agent`.

## Impact

- Pure internal improvements in `internal/agent`, `internal/voice/brain`, `internal/persona`, `cmd/duq`, and `voice/src/duq_voice` (`A-1`, `A-2`, `A-3`, `A-6`, `A-25`).
- Zero Protobuf breaking changes, zero new dependencies, zero SQL migrations, zero `.env` changes, and zero extra containers.

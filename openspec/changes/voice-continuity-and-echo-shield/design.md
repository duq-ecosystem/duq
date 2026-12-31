## Context

Duq's live voice architecture (`A-25`) splits real-time audio framing, VAD, Smart Turn, speaker verification, STT, and TTS in `P-7` (`duq-voice`) from conversation state, context assembly, and tool gating in `P-1` (`internal/agent` and `internal/voice/brain`). In production testing on `node/laptop`, two systemic issues degraded multi-turn voice conversations:
1. `P-1` passed `CheapEngine` (`VoiceService.Brain`) only `Snapshot.Summary` (from the latest `context.compacted`, which may be hours and 100+ turns old on a 1M-token window) plus the last `8` messages (`4` turns) of `TalkerMessages`, creating a large amnesia gap and busting KV-cache prefixes on every turn. Silent `[token watchdog]` notices (`NO_REPLY`) also leaked into `talkerTurns`, `Interrupted` flags were discarded from history, and `Brain` lacked direct read-only `journal` access.
2. `P-7` (`BareVoiceSession`) lowered its barge-in STT echo check cutoff to `score < 0.20` and post-playback echo guard to `650 ms` (`verify_score < 0.25`), whereas real laptop speaker bleed from Piper TTS arrives `0.8–1.5 s` after `ack_down_seq == sent_seq` (due to OS pipe buffering into `pw-play`) and reaches cosine scores `0.201–0.354` against adapted owner embeddings.

## Goals / Non-Goals

**Goals:**
- Guarantee zero missing interactive turns between `Snapshot.Summary` and the active voice utterance (up to `100` uncompacted turns in `Agent` and `160` messages in `Brain`, bounded by `Fits`).
- Keep `<conversation_history>` prefixes chunk-stable across consecutive turns so prompt caching remains effective even when a fresh engine session is opened after barge-in.
- Keep `TalkerMessages` free of silent autonomous notices (`NO_REPLY`), raw tool JSON dumps, and unmarked mid-speech truncations, and expose read-only `journal` lookback directly to `VoiceService.Brain`.
- Eliminate self-barge-in and post-playback self-echo loops (including leading echo-clause bleed when the owner speaks right as TTS finishes) without delaying or blocking genuine owner barge-in.
- Allow longer natural spoken output when the owner explicitly asks for a story, detailed explanation, or barge-in test while preserving 1-2 sentence brevity by default.

**Non-Goals:**
- Changing model tiers in `models.json` or replacing the dual-loop `CheapEngine` + `ask_agent`/`ui_task` architecture (`A-22`, `A-25`).
- Adding external Python or Go dependencies, database migrations, or new configuration variables (`A-10`).

## Decisions

### 1. Gap-free `TalkerMessages` anchored to `summaryThrough` (`internal/agent`)
- `thread` records `summaryThrough int64` whenever `state.compact` folds `context.compacted`.
- `state.talkerTurns` stores `[]talkerTurn` (`turn int64`, `msgs []dialog.Message`), capped by `retainTalkerTurns`:
  - Keep at least the latest `talkerKeepTurns = 30` interactive turns (preserving continuity immediately after compaction).
  - Keep *all* interactive turns with `turn > mainThread().summaryThrough`, up to `maxTalkerTurns = 100` (`200` messages, ~25 KB of clean text).
- Filtering rules in `state.reply` and `buildTurnTalkerMsgs`:
  - Only `mainSession` turns other than `kindSignal` and `kindTrigger` are considered.
  - Autonomous turns (`kinds[t.input.Kind].autonomous`, such as `kindNotice` and `kindVersion`) are skipped whenever `visible(d.Message.Text(), false)` is false (`NO_REPLY`).
  - `buildTurnTalkerMsgs` strips `ToolCall`/`ToolResponse`/`Reasoning` parts, drops literal `NO_REPLY` assistant texts (substituting `"[delegated]"` only if an owner message had a tool-only reply so user/assistant alternation holds), and appends `" [interrupted mid-speech]"` when `d.Interrupted` is `true` on a visible spoken reply. Same logic applies to `pendingTalk` entries in `ledger.recordTalk`.

### 2. Chunk-aligned `160`-message window and direct `journal` tool in `internal/voice/brain`
- Raise `maxTalkerHistoryMessages` from `8` to `160` (`80` interactive turns) with `talkerHistoryTrimStep = 20`.
- When `len(msgs) <= maxTalkerHistoryMessages`, `trimTalkerTail` keeps all messages intact (zero prefix shift). When `len(msgs) > maxTalkerHistoryMessages`, `excess := len(msgs) - maxTalkerHistoryMessages` is rounded up to the next multiple of `talkerHistoryTrimStep` (`((excess + step - 1) / step) * step`) and advanced to the next `dialog.User` message. Consequently, the `<conversation_history>` prefix stays byte-identical for 10 consecutive turns at a time.
- Add optional `Journal *tools.Tool` to `voicebrain.Config`, wired in `cmd/duq/core.go` from the existing read-only `lookback` tool (`agent.NewLookback`), and include it in `Brain.talkerTools` (`Bounded: true`, `Consequences: false`). Calling `journal` executes synchronously inside the `CheapEngine.Step` MCP/tool loop without triggering `hasDelegated` or `EnqueueTask`.

### 3. Acoustic drain guard, `< 0.38` barge-in double-gate, and leading-echo stripping (`voice/src/duq_voice/session.py`)
- **Barge-in STT double-gate (`_BARGE_ECHO_CHECK_MAX_SCORE = 0.38`)**: In `_evaluate_barge_in`, whenever `matched` is true and `score < 0.38`, transcribe `pcm_snap` and check `self._is_echo_or_empty(words)`. If `True` (active TTS echo or breath filler), evict old frames down to `7680` bytes and continue playback uninterrupted. High-confidence owner speech (`score >= 0.38`) still skips STT during barge-in, and lower-score owner double-talk (`0.18..0.37`) with non-echo words still commits barge-in immediately.
- **Post-playback drain guard (`1800 ms` initial / `1500 ms` post-ack)**: In `play_text`, set `self._echo_guard_until_ms = self._now_ms() + unacked_ms + 1800.0`, clear `self._utt_preroll`, and in `on_audio_up` tighten post-ack drain to `min(self._echo_guard_until_ms, self._now_ms() + 1500.0)` so the entire `pw-play` pipe + speaker + room decay window is covered.
- **Post-playback full & prefix echo filtering (`_ECHO_GUARD_MAX_SCORE = 0.42`)**:
  - In `_finalize_utterance`, when `echo_guarded` is true and `(self._verify_speaker is None or verify_score < 0.42)`:
    1. Drop the utterance if `self._is_echo_or_empty(user_text, utt_echo_text)` is true.
    2. Otherwise run `_strip_leading_echo_prefix(user_text, utt_echo_text)`: split `user_text` at sentence punctuation (`.`, `!`, `?`, `;`), and if the leading clause(s) are echo of the tail of `utt_echo_text` while the remaining text is non-empty and not echo, strip the leading echoed prefix so only the owner's actual words reach `Brain`.

### 4. Adaptive length & grounded recall in `Compiled.Talker` (`internal/persona/talker.md`)
- Update `talker.md` within `MaxTalkerBytes = 1200` to specify:
  - Default 1-2 short TTS sentences, expanding naturally when the owner asks for a story, detailed explanation, or barge-in test; zero Markdown, lists, code, or raw URLs.
  - Treat `<conversation_summary>`, history, and `[interrupted mid-speech]` markers as ground truth; call `journal` for older turns not in view, `ui_task` for browser/desktop UI, or `ask_agent` for live checks/actions — never guess facts or claim unverified outcomes.

## Risks / Trade-offs

- **[Risk] Slightly larger `CheapEngine` input token count on long uncompacted days** → Bounded at `160` clean text-only messages (~15–25 KB, ~5k–7k tokens) with chunk-aligned prefix stability so prompt cache hits absorb >85% of input tokens, keeping TTFA sub-second.
- **[Risk] Extra ~60 ms GigaAM STT call on barge-in when `0.20 <= score < 0.38`** → GigaAM ONNX on 0.4–0.7s PCM takes ~35–60 ms off-loop (`asyncio.to_thread`), completely imperceptible to a human interrupter while preventing 100% of catastrophic false self-interruptions and broken `end_call` farewells.

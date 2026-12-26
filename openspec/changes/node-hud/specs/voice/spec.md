## ADDED Requirements

### Requirement: Live AudioDown HUD phase and subtitle telemetry

`duq-voice` SHALL emit `AudioDown.hud` (`HudState`) on `Stream` transitions: `HUD_PHASE_LISTENING` on speech onset and barge-in `CONTROL_CLEAR`, `HUD_PHASE_THINKING` with `user_text` upon utterance transcription, `HUD_PHASE_SPEAKING` with `assistant_text` during TTS clause playback, and `HUD_PHASE_IDLE` when playback finishes or `CONTROL_STOP_MIC` closes the mic window.

#### Scenario: Pipeline: Voice session emits HudState across listening, thinking, speaking, barge-in, and idle
- **GIVEN** `BareVoiceSession` and `StreamHub` processing `AudioUp` frames, `play_text`, barge-in, and `BrainCommand(stop_mic=true)`
- **WHEN** an utterance is transcribed, spoken, interrupted, and stopped
- **THEN** `AudioDown.hud` transitions through `HUD_PHASE_LISTENING`, `HUD_PHASE_THINKING` (with `user_text`), `HUD_PHASE_SPEAKING` (with `assistant_text`), `HUD_PHASE_LISTENING` on `CONTROL_CLEAR`, and `HUD_PHASE_IDLE` on `CONTROL_STOP_MIC`

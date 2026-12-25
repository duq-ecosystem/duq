## ADDED Requirements

### Requirement: Silent talker replies emit no audio, close open mic window, and leave zero placeholder turns

`internal/voice/brain` SHALL pass talker replies through `agent.Visible` so `NO_REPLY` never triggers TTS synthesis or journal events, and SHALL send `BrainCommand{StopMic: true}` when non-delegated, causing `duq-voice` to emit `CONTROL_STOP_MIC` so `duq-node` immediately closes its post-wake active window. `internal/node/voice` SHALL require speech-energy `WakeEvidence` (>=4 voiced 80-ms steps in the 16-step window) before firing a wake-word hit.

#### Scenario: Pipeline: Silent talker reply sends stop_mic without TTS or journal events
- **GIVEN** `internal/voice/brain` whose `CheapEngine` replies with `NO_REPLY` and does not call `ask_agent`
- **WHEN** `Brain` handles `BrainEvent{UserText: ...}`
- **THEN** `Brain` sends `BrainCommand{StopMic: true}` with empty `Text` and calls `CommitTalk` zero times

#### Scenario: Pipeline: CONTROL_STOP_MIC closes node active window back to wake-word mode
- **GIVEN** a `voiceSession` with an active open-mic window (`activeUntil` in the future)
- **WHEN** `handleDown` receives `AudioDown{Control: CONTROL_STOP_MIC}`
- **THEN** `activeUntil` is cleared, `Wake.Reset()` is called, and subsequent silent frames are held in wake preroll instead of streamed

#### Scenario: Pipeline: WakeWord rejects score spike without speech energy evidence
- **GIVEN** a `WakeWord` whose ONNX classifier returns `0.95` on silent/zero PCM frames
- **WHEN** `Feed` processes those frames
- **THEN** `Feed` returns `0` because fewer than 4 voiced 80-ms steps occurred in the 16-step window

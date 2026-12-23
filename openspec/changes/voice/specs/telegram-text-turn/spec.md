## ADDED Requirements

### Requirement: Telegram supports inbound voice messages and modality-aware replies

`telegram.Receive` SHALL download private `m.Voice` audio bounded by `DUQ_VOICE_MAX_BYTES` and pass it to `intake` for `speech.Transcribe`. The model SHALL see `[channel: telegram, modality: voice, reply_modes: text,voice]`, and `telegram.SendVoice` SHALL deliver voice replies when voice modality is selected.

#### Scenario: Pipeline: Inbound Telegram voice message is transcribed and answered by voice
- **GIVEN** an owner voice message in Telegram and `speechtest.Memory` returning `"сколько времени"`
- **WHEN** the turn completes with default reply modality
- **THEN** `speech.Transcribe` is called once, the model sees `[channel: telegram, modality: voice, reply_modes: text,voice]`, and `telegram.SendVoice` is called with synthesized OGG bytes

## MODIFIED Requirements

### Requirement: Single-owner voiceprint enrollment and speaker verification

`users.voiceprint` SHALL persist the owner's speaker embedding synced to `duq-voice` via `SetOwnerVoiceprint`, and `voice_profile` SHALL enroll, blend, inspect, and clear it. `duq-voice` SHALL trim silent frames before embedding extraction, verify live utterances against voiced raw and voiced denoised PCM (`0.25` default cosine threshold), and emit `HudState.status_text` when rejecting non-owner speech.

#### Scenario: Pipeline: Owner voiceprint rejects foreign speech and accepts enrolled owner speech
- **GIVEN** `duq-voice` configured with an enrolled owner speaker embedding via `SetOwnerVoiceprint`
- **WHEN** a foreign speaker utterance and an owner utterance arrive on a voice stream
- **THEN** the foreign utterance is rejected without emitting a `BrainEvent` and the owner utterance is accepted

#### Scenario: Pipeline: Voice profile tool enrolls, blends, reports status, and clears owner voiceprint
- **GIVEN** `internal/speech/tools.ProfileTool` backed by `speech.Speech` and `VoiceprintStore`
- **WHEN** `enroll_last`, `enroll_file` (blending), `status`, and `clear` are invoked
- **THEN** the voiceprint is extracted, blended, persisted, synced via `SetOwnerVoiceprint`, reported, and cleared

#### Scenario: Pipeline: Voiced raw speaker check trims silence and emits mismatch status
- **GIVEN** `BareVoiceSession` with an active `SpeechDenoiser` and a `SherpaSpeakerVerifier` whose owner voiceprint was enrolled from raw pre-denoiser speech
- **WHEN** an owner utterance with a long trailing silence tail arrives (where denoised or silence-padded PCM falls below threshold while voiced raw PCM matches) and a foreign utterance subsequently fails verification
- **THEN** `SherpaSpeakerVerifier.extract_embedding` strips silent 20 ms frames before pooling, the owner utterance matches via voiced raw PCM and emits `HUD_PHASE_THINKING`, and the rejected foreign utterance emits `HUD_PHASE_IDLE` with `status_text="Voice filtered (speaker mismatch)"`

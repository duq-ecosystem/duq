## ADDED Requirements

### Requirement: CGO-free Windows native WASAPI communications audio, Opus DLL codec, and OrtApi wake-word
On `windows/amd64` (`CGO_ENABLED=0`), `internal/node/voice.Open` SHALL wire Win32 COM WASAPI audio (`WasapiRecorder` and `WasapiPlayer` with `IAudioClient2` `AudioCategory_Communications`, `AUTOCONVERTPCM | SRC_DEFAULT_QUALITY` at 16 kHz mono s16le, silent-flag zero-fill, and `Stop`+`Reset`+`Start` flush), `opus.dll` framing, and `onnxruntime.dll` `OrtApi` `openWakeWord` inference. `Manager.WindowsScript` SHALL provision `wake` models and SHA-256-verified `onnxruntime.dll` and `opus.dll`.

#### Scenario: Pipeline: Windows OrtApi runner initializes UTF-16 sessions and executes openWakeWord tensors
- **GIVEN** an `OrtAPIRunner` backed by a fake `OrtApiBase` / `OrtApi` vtable supporting API version fallback (`17` down to `14`)
- **WHEN** `NewOrtAPIRunner` loads `melspectrogram.onnx`, `embedding_model.onnx`, and wake classifier models and executes `RunMel`, `RunEmbedding`, `RunClassifiers`, and `Close`
- **THEN** it passes UTF-16 model paths to `CreateSession`, queries dynamic input/output names via `OrtAllocator`, runs float32 tensors cleanly, formats `OrtStatus` errors via `GetErrorMessage` + `ReleaseStatus`, and releases all sessions, memory info, options, and env handles

#### Scenario: Pipeline: CGO-free Windows Opus DLL codec frames 20ms 16kHz PCM and resolves DLL search paths
- **GIVEN** `ResolveWindowsOpusPaths` and an `OpusDLLCodec` bound to fake `opus_*` procedures
- **WHEN** `ResolveWindowsOpusPaths` resolves search candidates and `Encode`, `Decode`, and `Close` run on 640-byte PCM frames and error codes
- **THEN** candidate resolution prioritizes `filepath.Dir(onnxLib)`, executable directory, and `"opus.dll"`, valid 20 ms frames round-trip, signed 32-bit negative C return codes surface errors without slice bounds panics, and `Close` destroys encoder and decoder handles

#### Scenario: Pipeline: Windows WASAPI communications audio streams 16kHz mono PCM, zero-fills silent packets, and flushes on barge-in
- **GIVEN** `WasapiRecorder` and `WasapiPlayer` backed by fake Win32 COM `IMMDeviceEnumerator`, `IMMDevice`, `IAudioClient2`, `IAudioCaptureClient`, and `IAudioRenderClient` vtables
- **WHEN** `Capture` reads normal and `AUDCLNT_BUFFERFLAGS_SILENT` packets and `WritePCM` writes PCM chunks across padding checks, `AUDCLNT_E_DEVICE_INVALIDATED` recovery, and `Flush`
- **THEN** both streams configure `AudioCategory_Communications` (`cbSize=16`) and 16 kHz mono 16-bit `WAVEFORMATEX` with `AUTOCONVERTPCM | SRC_DEFAULT_QUALITY`, silent packets emit zero-filled PCM, `WritePCM` respects available buffer padding and recovers from invalidated endpoints, and `Flush` invokes `Stop`, `Reset`, and `Start`

#### Scenario: Pipeline: Windows PowerShell node installer provisions SHA-256 verified ONNX Runtime, Opus DLL, and wake models
- **GIVEN** a `nodes/manager.Manager` with an active invite token
- **WHEN** `WindowsScript` renders `install.ps1`
- **THEN** the script provisions `Duq\voice`, extracts `wake` models from `/node-install/<token>/voice-assets.tar.gz` via `tar.exe -xzf`, downloads and SHA-256-verifies `onnxruntime.dll` and `opus.dll`, and writes `DUQ_NODE_WAKE_DIR`, `DUQ_NODE_WAKE_THRESHOLD=0.5`, and `DUQ_NODE_ONNX_LIB` when voice setup succeeds

### Requirement: Zero-touch Windows OTA voice auto-bootstrap over node-authenticated assets
`cmd/duq` SHALL serve `GET /node-voice-assets.tar.gz` authenticated by `Authorization: node <id-or-name>:<key>`. On `windows/amd64` when `DUQ_NODE_WAKE_DIR` is unset, `cmd/duq-node` SHALL run `EnsureWindowsVoiceAssets` to validate or provision `wake/*.onnx` and SHA-256-verified `onnxruntime.dll` and `opus.dll` under `%LOCALAPPDATA%\Duq\voice`, skipping voice on bootstrap errors while preserving fail-fast for explicit `DUQ_NODE_WAKE_DIR`.

#### Scenario: Pipeline: Node-authenticated voice assets endpoint and Windows auto-bootstrapper provision wake models and verified DLLs
- **GIVEN** `nodeVoiceAssetsHandler` guarding `/node-voice-assets.tar.gz` with `validateNodeAuth`, `EnsureWindowsVoiceAssets`, and `openNodeVoice`
- **WHEN** an already-paired `windows/amd64` node without `DUQ_NODE_WAKE_DIR` starts with missing or cached assets (or when bootstrap encounters an error or `DUQ_NODE_WAKE_DIR` is `"off"` or explicitly set)
- **THEN** `/node-voice-assets.tar.gz` rejects unauthenticated/non-GET requests and streams gzip tar assets to authenticated nodes, `EnsureWindowsVoiceAssets` skips network I/O when valid models and SHA-256-matching DLLs exist or atomically extracts `wake/*.onnx` and verified NuGet DLLs when missing, and `openNodeVoice` wires `node.Voice` on `windows/amd64` without failing node startup on bootstrap errors

### Requirement: Rolling-window double-talk barge-in without playback holds and protected Thinking HUD
`BareVoiceSession` SHALL play TTS without `CONTROL_HOLD` or `CONTROL_RESUME` pauses, clear uncommitted `_utt_pcm` at `play_text` start, evaluate barge-in over a rolling `_speech_pcm` window using `verify_barge_in` (evicting low-score `< 0.08` non-owner prefixes without locking out the mic, and filtering active-clause TTS echo on marginal `< 0.20` scores), carry `_utt_barge_verified` into `_finalize_utterance`, and protect `HUD_PHASE_THINKING` from unverified noise.

#### Scenario: Pipeline: Rolling double-talk barge-in skips playback holds and preserves Thinking HUD
- **GIVEN** `SherpaSpeakerVerifier`, `_LazySpeechRuntime`, `StreamHub`, and `BareVoiceSession` with an enrolled owner voiceprint
- **WHEN** stale pre-playback noise precedes `play_text`, double-talk speech grows across 400 ms (`12800` B) initial and 160 ms (`+8`-frame) rolling probes running `verify_barge_in` and STT concurrently until barge-in commits, the post-barge-in utterance finalizes, and background noise or a silent `BrainCommand` arrives during `HUD_PHASE_THINKING`
- **THEN** `play_text` clears stale `_utt_pcm` and emits zero `CONTROL_HOLD`/`CONTROL_RESUME` frames, rolling barge-in succeeds once double-talk similarity reaches `barge_threshold` and carries `_utt_barge_verified` through `_finalize_utterance`, unverified noise during `_thinking` neither emits `HUD_PHASE_LISTENING` nor `"Voice filtered (speaker mismatch)"`, and a silent non-status `BrainCommand` clears `_thinking` to `HUD_PHASE_IDLE`

### Requirement: Audible desktop incoming call chime and ringing state protection
`pkg/node` SHALL clear prior `streaming` windows on `CONTROL_RING`, buffer preroll without running `Wake.Feed` or idle expiry while `ringing`, pace a synthesized 16 kHz two-tone chime inside `playLoop` when `Wake != nil && !DisableRingtone && !Muted()`, and flush `Player` when leaving `ringing`. `HudServer.Publish` SHALL always reveal the desktop HUD when `phase == "ringing"`.

#### Scenario: Pipeline: Desktop node plays two-tone ringtone in playLoop, shields ringing from wake-word and expiry, and reveals HUD
- **GIVEN** a wake-capable `pkg/node` voice session and `HudServer` with an attached `HudDesktop`
- **WHEN** `CONTROL_RING` arrives during an expiring `streaming` window, captured mic frames arrive while ringing, the ringtone plays and repeats in `playLoop`, and the call is accepted, declined, muted, or stopped
- **THEN** `HudServer.Publish` calls `SetVisible(true)` on every `"ringing"` update, `Wake.Feed` and `clearCallAndIdle` are suppressed while `ringing`, `playLoop` writes 18-frame two-tone chime bursts without concurrent `WritePCM` writers, and leaving `ringing` flushes `Player` immediately

### Requirement: Post-end_call voice speech suppression
`internal/voice/brain` SHALL suppress post-call voice speech on a node when `end_call` completes uninterrupted (or has a silent reply): it SHALL clear warm session and carry state, invoke `OnHangUp`, omit post-playback `"Working…"` lease renewal, and skip `Speech.Converse` for late `ui_task` and approval notifications until the next user voice utterance arrives on that node.

#### Scenario: Pipeline: Uninterrupted end_call suppresses post-call voice speech without reopening Working lease
- **GIVEN** `internal/voice/brain` running an in-flight `ui_task` (or delegated task) when the talker invokes `end_call`
- **WHEN** farewell playback completes uninterrupted (or `end_call` has a silent reply) and the in-flight `ui_task` subsequently finishes, followed later by a new user voice utterance
- **THEN** `Brain` invokes `OnHangUp`, emits zero `"Working…"` `BrainCommand`s after farewell completion, commits the `ui_task` result without calling `Speech.Converse` while suppressed, and clears suppression when the next user utterance arrives

### Requirement: Confirmed desktop call persistence and monotonic active window extension
`pkg/node` SHALL track `callConfirmed` on `voiceSession` (set on `AcceptCall`, `HUD_PHASE_THINKING`, `HUD_PHASE_SPEAKING`, and downlink `OpusFrame`; cleared on stream reset, deactivation, `CONTROL_RING`, and expiry), returning `voiceCallSafetyWindow` (5m) once confirmed and `voiceIdleWindow` (15s) when unconfirmed, and SHALL extend `activeUntil` monotonically so `HUD_PHASE_LISTENING` never shortens an active window.

#### Scenario: Pipeline: Confirmed desktop call persists 5 minutes and HUD_PHASE_LISTENING never shortens active window
- **GIVEN** a wake-capable `pkg/node` voice session
- **WHEN** a call is confirmed via `HUD_PHASE_THINKING`, `HUD_PHASE_SPEAKING`, downlink `OpusFrame`, or `AcceptCall` and a subsequent `HUD_PHASE_LISTENING` arrives during a 45s+ background task (whereas an unconfirmed `TriggerListen` receives no confirmation)
- **THEN** `HUD_PHASE_LISTENING` never shortens `activeUntil`, the confirmed desktop call remains active across multi-minute pauses up to `voiceCallSafetyWindow` (5m) until `StopListen`, `CONTROL_STOP_MIC`, or 5m expiry, and unconfirmed triggers still expire after `voiceIdleWindow`

### Requirement: Adaptive barge-in RMS guard, preroll-free speaker verification, and 0.55 near-field isolation
`Settings.from_env` SHALL default `DUQ_VOICE_SPEECH_MIN_RMS=350.0` and `DUQ_VOICE_BARGE_IN_MIN_RMS=550.0`. `pkg/node` SHALL buffer 65 wake preroll frames (`1.3 s`). `SherpaSpeakerVerifier` SHALL adapt `_adapted` at `>= 0.35` (`1.5 s`) and verify `>= 9600` B clips. `BareVoiceSession` SHALL guard unacked playback + reverb tails (`_echo_guard_until_ms`) against self-echo, gate barge-in at `min(1150.0, 0.12 * _owner_rms_ema)`, and `StreamHub.start_converse` SHALL ring idle nodes.

#### Scenario: Pipeline: Adaptive barge-in guard and post-onset speaker check reject background video
- **GIVEN** `BareVoiceSession`, `StreamHub`, and `SherpaSpeakerVerifier` with `barge_in_min_rms=900.0`, `speech_min_rms=450.0`, and an enrolled owner voiceprint
- **WHEN** a verified owner utterance calibrates `_owner_rms_ema`, background video plays during `play_text`, the owner interrupts across loud onset and unstressed sustain syllables, a short foreign blip (`"Okay."` / `"Oh."`) arrives on an unconfirmed wake-word turn, and `start_converse` is invoked on an idle (`!in_call`) node
- **THEN** onset/sustain hysteresis blocks background video while preserving contiguous owner syllables for immediate `verify_barge_in` interruption (including post-AEC `0.60 s` tail scoring), unconfirmed wake-word short blips and breath fillers are rejected without opening a confirmed call, and `start_converse` on an idle node rings via `CONTROL_RING` until `call_accepted`

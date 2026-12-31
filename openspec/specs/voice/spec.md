# voice Specification

## Purpose

Integrates live full-duplex voice over `duq-node` (TLS 1.3 + SPKI pinning), Telegram voice messages with modality choice, built-in speech tools, and the internal ACP brain server backed by the isolated `duq-voice` service.

## Requirements

### Requirement: Voice service isolation and speech port

The core (`P-1`) SHALL reach `duq-voice` (`P-7`) exclusively over the internal Docker network `voice` using `internal/speech.Speech` (`Transcribe`, `Synthesize`, `Converse`) dialed through `dialService(DUQ_VOICE_ADDR)`. `P-7` SHALL hold zero Duq secrets, zero Postgres credentials, and zero published host ports.

#### Scenario: Pipeline: Core connects to Speech over internal dialService
- **GIVEN** `coreSetup` with `DUQ_VOICE_ADDR=voice:9094`
- **WHEN** `Transcribe` is called on the wired `speech.Speech`
- **THEN** it dials `voice:9094` via `serviceDial` without passing through `public()` SSRF filtering

### Requirement: Built-in speech tools pass through the approval gate

The core SHALL register built-in speech tools (`voice_synthesize`, `voice_transcribe`, `voice_converse`, `set_reply`) through `approval.Gate` with `Consequences: false`.

#### Scenario: Pipeline: Built-in voice_converse tool invokes Speech.Converse
- **GIVEN** an agent turn whose model calls `voice_converse` with `{"node":"kitchen","prompt":"Dinner is ready."}`
- **WHEN** the step executes through `approval.Gate`
- **THEN** `speechtest.Memory` records `Converse("kitchen", "Dinner is ready.")` and the tool succeeds without an approval card

### Requirement: Single node binary handles Linux device voice without a separate daemon

`duq-node` SHALL be the sole binary and systemd service on Linux audio devices, carrying both `NodeService` and full-duplex `NodeVoiceService.Stream` over one gRPC connection.

#### Scenario: Pipeline: PipeWire target resolver rejects missing echo-cancel nodes
- **GIVEN** a host PipeWire node list without `echo-cancel-capture`/`echo-cancel-playback` or `echo-cancel-sink`
- **WHEN** `ResolveTargets` checks available nodes
- **THEN** it returns an error naming the missing PipeWire AEC nodes without opening raw ALSA

### Requirement: Bidirectional VoiceService.Brain for live node speech
`P-1` SHALL stream `VoiceService.Brain` over `DUQ_VOICE_ADDR` with `cenkalti/backoff/v5` backoff, clearing uncommitted `pending` turns on disconnect, running `Engines[models.Cheap]` within `Fits` (`models.Cheap`) using immutable `Snapshot.TalkerSystem` (or `Snapshot.System`), placing `ActiveTasks` in the per-turn user header, offering `ask_agent` (`kind="task"`), canceling stale speculations silently, committing played turns via `CommitTalk`, and speaking `NotifyApprovalDone`.

#### Scenario: Pipeline: Canceled talker speculation leaves zero events in the journal
- **GIVEN** `internal/voice/brain` handling a `BrainEvent` with `user_text` for a node
- **WHEN** a newer `BrainEvent` with `user_text` for the same node cancels the in-flight `CheapEngine` speculation
- **THEN** zero events are appended to the journal for the canceled speculation

#### Scenario: Pipeline: Brain fits CheapEngine context by trimming oldest history turns while preserving current utterance
- **GIVEN** `internal/voice/brain` configured with a bounded `Fits` predicate and `Snapshot` whose history exceeds one `CheapEngine` request
- **WHEN** `Brain` handles a `BrainEvent` utterance or `NotifyApprovalDone`
- **THEN** `Brain` drops the oldest full `User` turns from history (and `Summary` only if required) until `Fits` holds while keeping the current voice message intact at the end of `Request.Messages`

#### Scenario: Pipeline: Committed talker reply appends atomic kind=talk batch with played_text
- **GIVEN** a completed `CheapEngine` speculation followed by `BrainEvent` with `playback_finished=true` and `played_text="Хорошо, посмотрю."`
- **WHEN** `brain` commits the turn
- **THEN** `journal` holds one atomic batch of `input.received` (`kind="talk"`, `channel="node"`, `node=<node>`, `modality="voice"`), `turn.started`, `model.replied` (`level="cheap"`, content `"Хорошо, посмотрю."`), `turn.finished`, and `answer.delivered`

#### Scenario: Pipeline: ActiveTasks and NotifyApprovalDone keep TalkerSystem immutable and speak in owner language
- **GIVEN** `internal/voice/brain` with `Snapshot.TalkerSystem`, `Snapshot.OwnerLanguage: "ru"`, empty `Snapshot.Messages`, and `Snapshot.ActiveTasks: []string{"[telegram] build report"}`
- **WHEN** a voice turn runs on node `"kitchen"` and `NotifyApprovalDone` is then called for `"delete_note"`
- **THEN** both `CheapEngine` calls carry `Request.System` equal to `Snapshot.TalkerSystem` without concatenation, the voice turn's last user message carries `[active tasks: [telegram] build report]`, and `Speech.Converse` on `"kitchen"` receives `CheapEngine`'s localized spoken reply

#### Scenario: Pipeline: NotifyApprovalDone omits client locale tag once conversation history exists
- **GIVEN** `internal/voice/brain` whose `Snapshot` holds `OwnerLanguage: "en"` alongside Russian `Messages`
- **WHEN** `NotifyApprovalDone` runs for `"apply_webhook_timeout"`
- **THEN** the `CheapEngine` request omits `[owner language: en]` so the spoken announcement follows the Russian conversation

#### Scenario: Pipeline: Disconnected Brain stream clears uncommitted pending turns
- **GIVEN** `internal/voice/brain` that sent a `BrainCommand` for a turn whose `playback_finished` never arrived before the `Brain` stream disconnected
- **WHEN** `Brain` reconnects on a fresh stream and handles the next `BrainEvent` for the same node
- **THEN** the stale uncommitted turn from the dead stream is absent from `CheapEngine`'s request messages

### Requirement: File-backed and channel-routed speech tools
`voice_synthesize` SHALL support `text`, `input_path`, `output_path`, `format`, and `send_to_channel` (via `speech.SendAudio`), and `voice_transcribe` SHALL support `file_path`, `audio_base64`, optional `mime_type` (auto-detected from extension), and `output_path`.

#### Scenario: Pipeline: voice_synthesize sends audio to current channel when send_to_channel is true
- **GIVEN** a turn whose context carries `speech.WithAudioSender`
- **WHEN** `voice_synthesize` is called with `{"text":"Привет","send_to_channel":true}`
- **THEN** `SendAudio` receives the synthesized `ogg_opus` bytes

### Requirement: Resilient Linux PipeWire flush and node stream epoch reset

`PipeWirePlayer.Flush()` and `procReader.Close()` SHALL treat intentional `SIGKILL` exit (`*exec.ExitError`, `os.ErrProcessDone`, `syscall.ESRCH`, `os.ErrClosed`, `syscall.EPIPE`) as `nil` so barge-in flushes do not terminate `NodeVoiceService.Stream`. On every new stream attempt (`runOnce`), `voiceSession` SHALL reset per-connection `epoch=1`, `seq=0`, `ackDownSeq=0`, `held=false`, `queue`, and `preroll` so downstream audio after a server restart is never dropped as a stale epoch.

#### Scenario: Pipeline: PipeWirePlayer Flush returns nil when killing active playback
- **GIVEN** an active `PipeWirePlayer` streaming PCM to a running subprocess
- **WHEN** `Flush()` is called on barge-in
- **THEN** `Flush()` returns `nil` and subsequent `WritePCM` restarts playback cleanly

#### Scenario: Pipeline: Node stream reconnect after barge-in resets epoch to 1
- **GIVEN** a `voiceSession` whose `epoch` reached `2` via `CONTROL_CLEAR`
- **WHEN** the gRPC stream drops and reconnects to a fresh server stream sending `AudioDown` with `epoch=1`
- **THEN** `voiceSession` resets `epoch` to `1` and passes the decoded PCM to `Player.WritePCM`

### Requirement: Immediate talker snapshot updates and joining isolation during active turns

`Agent.CommitTalk` SHALL immediately make the committed `kind="talk"` exchange visible in `Agent.Snapshot()` even while a `Default` turn is running, without mutating runner-owned `ledger.state`. `joining` SHALL ignore `kindTalk` turns so concurrent talker commits do not stop `message-joins-turn` on active channels.

#### Scenario: Pipeline: CommitTalk updates Snapshot while a Default turn is blocked
- **GIVEN** an `Agent` whose `Default` engine is blocked inside `Step`
- **WHEN** `CommitTalk` appends a `kind="talk"` exchange
- **THEN** `Agent.Snapshot().Messages` immediately includes both the user and assistant messages of that talk turn before `Step` finishes

#### Scenario: Pipeline: CommitTalk does not stop joining on a running Telegram turn
- **GIVEN** an `Agent` running a Telegram `Default` turn with `joining` active
- **WHEN** `CommitTalk` commits a `kind="talk"` turn on a voice node and a second Telegram message arrives
- **THEN** `joining` still offers the second Telegram message to the running turn and records `turn.joined`

### Requirement: Serialized per-node playback and non-blocking speech processing

`StreamHub` SHALL serialize `play_text` calls per node across `BrainCommand` and `Converse` via a per-node lock, `BareVoiceSession._commit_barge_in` SHALL clear `_playing` immediately before asynchronous cancel hooks, and `BareVoiceSession` SHALL offload ONNX inference (`transcribe_pcm`, `is_complete`, clause `synthesize_pcm`) from the asyncio event loop.

#### Scenario: Concurrent Converse and BrainCommand serialize without interleaving
- **GIVEN** an active node running a `BrainCommand` playback
- **WHEN** `start_converse` is called concurrently for the same node
- **THEN** `Converse` waits for the per-node lock and emits its frames sequentially after the active playback finishes without interleaved packets

### Requirement: Upstream half-close drains downstream audio in Link.Stream

`Link.Stream` SHALL continue forwarding `AudioDown` frames until `forwardDown` completes when `forwardUp` finishes cleanly on `io.EOF`.

#### Scenario: Pipeline: Upstream EOF drains remaining downstream frames
- **GIVEN** an active `Link.Stream` tunnel where the client sends `CloseSend()` while the server still has `AudioDown` frames to send
- **WHEN** `forwardUp` returns `nil`
- **THEN** `Link.Stream` waits for `forwardDown` to deliver all remaining `AudioDown` frames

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

### Requirement: Live AudioDown HUD phase and subtitle telemetry

`duq-voice` SHALL emit `AudioDown.hud` (`HudState`) on `Stream` transitions: `HUD_PHASE_LISTENING` on speech onset and barge-in `CONTROL_CLEAR`, `HUD_PHASE_THINKING` with `user_text` upon utterance transcription, `HUD_PHASE_SPEAKING` with `assistant_text` during TTS clause playback, and `HUD_PHASE_IDLE` when playback finishes or `CONTROL_STOP_MIC` closes the mic window.

#### Scenario: Pipeline: Voice session emits HudState across listening, thinking, speaking, barge-in, and idle
- **GIVEN** `BareVoiceSession` and `StreamHub` processing `AudioUp` frames, `play_text`, barge-in, and `BrainCommand(stop_mic=true)`
- **WHEN** an utterance is transcribed, spoken, interrupted, and stopped
- **THEN** `AudioDown.hud` transitions through `HUD_PHASE_LISTENING`, `HUD_PHASE_THINKING` (with `user_text`), `HUD_PHASE_SPEAKING` (with `assistant_text`), `HUD_PHASE_LISTENING` on `CONTROL_CLEAR`, and `HUD_PHASE_IDLE` on `CONTROL_STOP_MIC`

### Requirement: Connection-scoped StreamHub lifecycle and multi-rate WAV normalization

`StreamHub.register` SHALL close any displaced connection for the same node and `StreamHub.unregister` SHALL only evict the disconnecting connection instance so overlapping node reconnects never drop the active session. `VoiceServiceServicer.Stream` SHALL await initial node registration via `asyncio.Event` without polling. `decode_wav_pcm` SHALL normalize multi-channel and non-16-kHz WAV audio to 16 kHz mono s16le PCM.

#### Scenario: Pipeline: Reconnecting node stream is not evicted by stale stream cleanup
- **GIVEN** a node registered on `StreamHub` whose new connection registers before the displaced connection calls `unregister`
- **WHEN** the displaced connection calls `unregister`
- **THEN** the displaced `down_queue` receives `None`, the new connection remains active in `StreamHub`, and `start_converse` succeeds on the new connection

#### Scenario: Pipeline: WAV decoder normalizes stereo and non-16kHz audio to 16kHz mono
- **GIVEN** a 48 kHz stereo 16-bit WAV byte buffer
- **WHEN** `decode_wav_pcm` decodes the buffer
- **THEN** it returns 16 kHz mono s16le PCM with matching millisecond duration

### Requirement: End-to-end voice call hang-up cancellation and post-hang-up Converse suppression

`StopListen` on `pkg/node` SHALL flush and close playback, block stale-epoch downlink reactivation, and emit `AudioUp.hang_up=true`. `StreamHub` SHALL cancel active playback and emit `BrainEvent.hang_up=true` and `CONTROL_STOP_MIC`. `Brain` SHALL cancel node speculation and suppress `node` channel `Speech.Converse` until the node's next user utterance.

#### Scenario: Pipeline: Hang up silences active playback, cancels server synthesis, and suppresses background Converse
- **GIVEN** an active voice call on node `"phone"` with queued `AudioDown` frames and an in-flight `ask_agent` background turn
- **WHEN** `VoiceController.StopListen()` runs on `"phone"` and the background turn subsequently calls `node.Channel.Send`
- **THEN** `"phone"` flushes `Player`, rejects stale-epoch `AudioDown` frames, sends `AudioUp{hang_up: true}`, `StreamHub` cancels `play_text` and emits `BrainEvent{hang_up: true}`, and `node.Channel.Send` skips `Speech.Converse` until a new user utterance arrives on `"phone"`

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

### Requirement: Full call lifecycle hold, talker end_call, outgoing voice_call, and honest delivery failure

Explicit voice calls SHALL stay open without a 15-second idle drop and enforce single-node floor exclusivity (active sessions suppress wake-word on other nodes; manual calls transfer floor). Talker MAY end calls via `end_call`. Duq MAY ring nodes via `voice_call`, and `node.Channel.Send` SHALL return an error on offline or hung-up nodes.

#### Scenario: Pipeline: Active session suppresses wake-word and manual call transfers floor
- **GIVEN** two connected voice nodes `"phone"` and `"laptop"` where `"phone"` is in an active voice session
- **WHEN** `"laptop"` sends a wake-word `AudioUp` (`wake_score > 0` plus trailing preroll frames), and later `"laptop"` starts an explicit manual call (`wake_score == 0`) after its suppression window
- **THEN** `StreamHub` suppresses `"laptop"`'s wake-word (`CONTROL_CLEAR` and `CONTROL_STOP_MIC` with `HUD_PHASE_IDLE`, zero `BrainEvent`s, `"phone"` stays `last_active_node`), and on `"laptop"`'s explicit manual call deactivates `"phone"` (`CONTROL_CLEAR`, `CONTROL_STOP_MIC`, and `BrainEvent{hang_up: true}`) and transfers the active floor to `"laptop"`

#### Scenario: Pipeline: End call plays farewell and stops mic only if uninterrupted
- **GIVEN** `VoiceServiceServicer` receiving a `BrainCommand` with `end_call=true` and non-empty farewell `text`
- **WHEN** `play_text` finishes without user barge-in
- **THEN** `duq-voice` emits `playback_finished=true` and sends `CONTROL_STOP_MIC` with `HUD_PHASE_IDLE`

#### Scenario: Pipeline: Outgoing voice_call returns declined or accepted from node UI
- **GIVEN** a connected voice node in idle state and `VoiceService.Call` ringing it with `CONTROL_RING` and `HUD_PHASE_RINGING`
- **WHEN** the node sends `AudioUp{call_accepted: true}` or `AudioUp{call_declined: true}`
- **THEN** `Call` returns `CALL_OUTCOME_ACCEPTED` (activating mic and speaking prompt) or `CALL_OUTCOME_DECLINED` (returning HUD to idle) without automatic Telegram forwarding

#### Scenario: Pipeline: Offline, nil speech, transient error, and suppressed voice return (false, error) so the core triggers send.failed.
- **GIVEN** `internal/channel/node` whose `Speech.Converse` returns `started=false, err=nil` or whose target node is voice-suppressed
- **WHEN** `Send` is called for that node
- **THEN** `Send` returns `(false, error)` so `Default` decides next steps without automatic forwarding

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

### Requirement: Single-buffer raw-PCM onset, foreground peak-drop turn end, and PipeWire WebRTC digital gain

`duq-voice` SHALL process 20 ms node PCM frames in a single raw-PCM buffer, trigger speech onset on `SileroVad` above flat `speech_min_rms` with a 500 ms preroll, and count end-of-turn silence below `max(speech_min_rms, 0.25 * _utt_peak_rms)`. Linux node setup SHALL pass `analog_gain_control=false digital_gain_control=true` to `libspa-aec-webrtc`. `pkg/node` SHALL extend `voiceIdleWindow` on `HUD_PHASE_IDLE` only with non-empty `assistant_text`, and gRPC links SHALL send HTTP/2 keepalive pings.

#### Scenario: Pipeline: Raw PCM foreground gate preserves speech onset and commits turn over background audio
- **GIVEN** a `BareVoiceSession` configured with `speech_min_rms > 0` and `barge_in_min_rms > 0` receiving sub-threshold ambient noise and quieter background audio
- **WHEN** near-field user speech occurs with preroll and then drops back to quieter background audio, followed by assistant playback over sub-threshold background audio and user barge-in
- **THEN** sub-threshold ambient frames open zero utterances, 500 ms preroll is preserved on onset without SNR inflation, the near-field utterance trims the background tail and commits promptly once foreground speech ends, sub-threshold background audio during playback triggers zero `CONTROL_HOLD` or `CONTROL_CLEAR` interruptions, and user speech above `barge_in_min_rms` interrupts cleanly

### Requirement: Single-owner voiceprint enrollment and foreground speaker verification

`users.voiceprint` SHALL persist the owner's speaker embedding synced to `duq-voice` via `SetOwnerVoiceprint`, and `voice_profile` SHALL enroll, blend, inspect, and clear it. `duq-voice` SHALL trim trailing non-foreground tails and silent frames before embedding extraction, verify live utterances against active foreground raw PCM (`0.25` default cosine threshold), and emit `HudState.status_text` when rejecting non-owner speech.

#### Scenario: Pipeline: Owner voiceprint rejects foreign speech and accepts enrolled owner speech
- **GIVEN** `duq-voice` configured with an enrolled owner speaker embedding via `SetOwnerVoiceprint`
- **WHEN** a foreign speaker utterance and an owner utterance arrive on a voice stream
- **THEN** the foreign utterance is rejected without emitting a `BrainEvent` and the owner utterance is accepted

#### Scenario: Pipeline: Voice profile tool enrolls, blends, reports status, and clears owner voiceprint
- **GIVEN** `internal/speech/tools.ProfileTool` backed by `speech.Speech` and `VoiceprintStore`
- **WHEN** `enroll_last`, `enroll_file` (blending), `status`, and `clear` are invoked
- **THEN** the voiceprint is extracted, blended, persisted, synced via `SetOwnerVoiceprint`, reported, and cleared

#### Scenario: Pipeline: Speaker check trims trailing silence and emits mismatch status
- **GIVEN** `BareVoiceSession` and a `SherpaSpeakerVerifier` with an enrolled owner voiceprint
- **WHEN** an owner utterance with a long trailing silence or background tail arrives and a foreign utterance subsequently fails verification
- **THEN** `BareVoiceSession` trims the trailing non-foreground tail before verification, `SherpaSpeakerVerifier.extract_embedding` strips silent 20 ms frames before pooling, the owner utterance matches and emits `HUD_PHASE_THINKING`, and the rejected foreign utterance emits `HUD_PHASE_IDLE` with `status_text="Voice filtered (speaker mismatch)"`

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
`BareVoiceSession` SHALL play TTS without `CONTROL_HOLD` or `CONTROL_RESUME` pauses, clear uncommitted `_utt_pcm` at `play_text` start, evaluate barge-in over a rolling `_speech_pcm` window using `verify_barge_in` (evicting `< 0.08` non-owner prefixes without mic lockout, and filtering active-clause TTS echo on `< 0.38` scores while allowing non-echo owner speech), carry `_utt_barge_verified` into `_finalize_utterance`, and protect `HUD_PHASE_THINKING` from unverified noise.

#### Scenario: Pipeline: Rolling double-talk barge-in skips playback holds and preserves Thinking HUD
- **GIVEN** `SherpaSpeakerVerifier`, `_LazySpeechRuntime`, `StreamHub`, and `BareVoiceSession` with an enrolled owner voiceprint
- **WHEN** stale pre-playback noise precedes `play_text`, double-talk speech grows across 400 ms (`12800` B) initial and 160 ms (`+8`-frame) rolling probes running `verify_barge_in` and STT concurrently until barge-in commits, the post-barge-in utterance finalizes, and background noise or a silent `BrainCommand` arrives during `HUD_PHASE_THINKING`
- **THEN** `play_text` clears stale `_utt_pcm` and emits zero `CONTROL_HOLD`/`CONTROL_RESUME` frames, rolling barge-in suppresses `< 0.38` active-clause TTS echo while committing genuine owner speech once double-talk similarity reaches `barge_threshold` and carries `_utt_barge_verified` through `_finalize_utterance`, unverified noise during `_thinking` neither emits `HUD_PHASE_LISTENING` nor `"Voice filtered (speaker mismatch)"`, and a silent non-status `BrainCommand` clears `_thinking` to `HUD_PHASE_IDLE`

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
`Settings.from_env` SHALL default `DUQ_VOICE_SPEECH_MIN_RMS=350.0` and `DUQ_VOICE_BARGE_IN_MIN_RMS=550.0`. `pkg/node` SHALL buffer 65 wake preroll frames (`1.3 s`). `SherpaSpeakerVerifier` SHALL adapt `_adapted` at `>= 0.35` (`1.5 s`) and verify `>= 9600` B clips. `BareVoiceSession` SHALL guard `1800/1500 ms` drain tails (clearing `_utt_preroll`) against `< 0.42` self-echo and leading echoed clauses, gate barge-in at `min(1150.0, 0.12 * _owner_rms_ema)`, and ring idle nodes on `start_converse`.

#### Scenario: Pipeline: Adaptive barge-in guard and post-onset speaker check reject background video
- **GIVEN** `BareVoiceSession`, `StreamHub`, and `SherpaSpeakerVerifier` with `barge_in_min_rms=900.0`, `speech_min_rms=450.0`, and an enrolled owner voiceprint
- **WHEN** a verified owner utterance calibrates `_owner_rms_ema`, background video plays during `play_text`, Piper TTS self-echo (`score < 0.38` during playback and `score < 0.42` or leading echo prefix during the `1500 ms` post-ack drain) arrives, the owner interrupts across loud onset and unstressed sustain syllables, a short foreign blip (`"Okay."` / `"Oh."`) arrives on an unconfirmed wake-word turn, and `start_converse` is invoked on an idle (`!in_call`) node
- **THEN** onset/sustain hysteresis and `< 0.38` active-clause STT filtering block background video and Piper self-barge-in while preserving owner barge-in, post-playback `< 0.42` full TTS echo is dropped and leading echoed clauses (`"Проверить. Говорю, отключайся давай."` -> `"Говорю, отключайся давай."`) are stripped cleanly, unconfirmed wake-word short blips and breath fillers are rejected without opening a confirmed call, and `start_converse` on an idle node rings via `CONTROL_RING` until `call_accepted`

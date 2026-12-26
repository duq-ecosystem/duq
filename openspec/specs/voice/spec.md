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
`P-1` SHALL stream `VoiceService.Brain` over `DUQ_VOICE_ADDR` with backoff reconnect, running `Engines[models.Cheap]` with immutable `Snapshot.TalkerSystem` (or `Snapshot.System`), placing `ActiveTasks` in the per-turn `[active tasks: ...]` user header, offering `ask_agent`, canceling stale speculations silently, committing played turns via `CommitTalk`, and speaking `NotifyApprovalDone` via `CheapEngine` (prepending `[owner language: <tag>]` only when `Snapshot` has no messages or summary yet).

#### Scenario: Pipeline: Canceled talker speculation leaves zero events in the journal
- **GIVEN** `internal/voice/brain` handling a `BrainEvent` with `user_text` for a node
- **WHEN** a newer `BrainEvent` with `user_text` for the same node cancels the in-flight `CheapEngine` speculation
- **THEN** zero events are appended to the journal for the canceled speculation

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

### Requirement: Unified node channel for delegated voice tasks and proactive speech
`internal/channel/node` (`Name() == "node"`) SHALL enqueue delegated tasks from `ask_agent` into `Receive` and deliver completed answers via `Speech.Converse`, returning `(false, nil)` without failing the turn when the target node is offline.

#### Scenario: Pipeline: Offline node does not fail delivery
- **GIVEN** `internal/channel/node` whose `Speech.Converse` returns `started=false, err=nil`
- **WHEN** `Send` is called for that node
- **THEN** `Send` returns `(false, nil)` and the turn completes as `answer.delivered`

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

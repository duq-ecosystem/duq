## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: Unified node channel for delegated voice tasks and proactive speech
**Reason**: Replaced by honest delivery failure (`send.failed` -> `wakeForFailure`) on offline or voice-suppressed nodes so Duq decides next steps without automatic Telegram forwarding.
**Migration**: Callers rely on `node.Channel.Send` returning `(false, error)` when `Converse` returns `started=false` or the node is voice-suppressed.

## ADDED Requirements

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

### Requirement: Streaming neural speech denoising and adaptive near-field ambient gate

`duq-voice` SHALL run 20 ms node PCM frames through a TPDF-dithered `GtcrnDenoiser` (`gtcrn_simple.onnx`) and track a non-VAD noise-floor EMA when `speech_min_rms > 0`. `pkg/node` SHALL extend `voiceIdleWindow` on `HUD_PHASE_IDLE` only when `assistant_text` is non-empty, and node/service gRPC links SHALL send HTTP/2 keepalive pings.

#### Scenario: Pipeline: Denoiser and SNR gate reject music and commit speech
- **GIVEN** a `BareVoiceSession` configured with a `SpeechDenoiser` and `speech_min_rms > 0` receiving continuous background music frames
- **WHEN** near-field user speech occurs over the background music and then returns to background music, followed by assistant playback over the same background music
- **THEN** background music alone opens zero utterances, the near-field utterance commits promptly once user speech ends despite continuing music, and background music during playback triggers zero `CONTROL_HOLD` or `CONTROL_CLEAR` interruptions

### Requirement: Clean talker dialogue window, strict talk-before-task chronology, and accurate barge-in played_text

`Agent` SHALL provide a clean `TalkerMessages` view retaining up to 30 interactive dialogue turns across compactions without silent `signal` dumps or raw multi-KB `ToolResponse` payloads, and deduplicate `pendingTalks` against already-folded `voice:` origins. `Brain` SHALL commit delegated `kind="talk"` turns before enqueuing `ask_agent` `kind="task"` turns, and `BareVoiceSession` SHALL latch `played_text_for_ack()` before advancing `ack_down_seq` on barge-in.

#### Scenario: Pipeline: Talker commits talk turn before ask_agent enqueues background task
- **GIVEN** `internal/voice/brain` handling a voice utterance that triggers `ask_agent`
- **WHEN** `CheapEngine.Step` returns the acknowledgment and delegated request
- **THEN** `CommitTalk` runs before `EnqueueTask`, recording `kind="talk"` before `kind="task"` in the journal

#### Scenario: Pipeline: Barge-in latches played_text before advancing ack_down_seq
- **GIVEN** a `BareVoiceSession` playing a multi-clause reply where only the first clause's `AudioDown.seq` has been acked
- **WHEN** `_commit_barge_in` interrupts playback and clears unplayed buffers
- **THEN** `play_text` reports only the acked clause as `played_text`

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

### Requirement: Single-owner voiceprint enrollment and speaker verification

`users.voiceprint` SHALL persist the owner's encoded speaker embedding and `Brain` SHALL sync it to `duq-voice` via `SetOwnerVoiceprint` on connect and reconnect. `voice_profile` (`enroll_last`, `enroll_file`, `status`, `clear`) SHALL enroll, blend, inspect, and clear the owner voiceprint, and `duq-voice` SHALL reject non-owner speech when a voiceprint is active.

#### Scenario: Pipeline: Owner voiceprint rejects foreign speech and accepts enrolled owner speech
- **GIVEN** `duq-voice` configured with an enrolled owner speaker embedding via `SetOwnerVoiceprint`
- **WHEN** a foreign speaker utterance and an owner utterance arrive on a voice stream
- **THEN** the foreign utterance is rejected without emitting a `BrainEvent` and the owner utterance is accepted

#### Scenario: Pipeline: Voice profile tool enrolls, blends, reports status, and clears owner voiceprint
- **GIVEN** `internal/speech/tools.ProfileTool` backed by `speech.Speech` and `VoiceprintStore`
- **WHEN** `enroll_last`, `enroll_file` (blending), `status`, and `clear` are invoked
- **THEN** the voiceprint is extracted, blended, persisted, synced via `SetOwnerVoiceprint`, reported, and cleared

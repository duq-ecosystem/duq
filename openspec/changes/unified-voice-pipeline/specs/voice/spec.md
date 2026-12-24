## REMOVED Requirements

### Requirement: Internal ACP server for duq-voice dual sessions
**Reason**: Replaced by `VoiceService.Brain` bidirectional gRPC stream over `DUQ_VOICE_ADDR` and `internal/channel/node`.
**Migration**: Remove `internal/voice/acpserver`, `internal/channel/voice`, `DUQ_VOICE_ACP_ADDR`, `DUQ_VOICE_BRAIN_TRANSPORT`, `DUQ_VOICE_BRAIN_ADDR`, and delete `channel = 'voice'` from `channel_accounts` via migration `0014_drop_voice_channel.sql`.

## ADDED Requirements

### Requirement: Bidirectional VoiceService.Brain for live node speech
`P-1` SHALL connect to `P-7` via `VoiceService.Brain(stream BrainCommand) returns (stream BrainEvent)` over `DUQ_VOICE_ADDR` with exponential-backoff reconnect, running `Engines[models.Cheap]` with `Snapshot` (including `ActiveTasks`) and local `ask_agent` tool (`EnqueueTask`), canceling stale speculations per node without journal events, committing played turns via `CommitTalk`, and announcing `NotifyApprovalDone` on the last active node.

#### Scenario: Pipeline: Canceled talker speculation leaves zero events in the journal
- **GIVEN** `internal/voice/brain` handling a `BrainEvent` with `user_text` for a node
- **WHEN** a newer `BrainEvent` with `user_text` for the same node cancels the in-flight `CheapEngine` speculation
- **THEN** zero events are appended to the journal for the canceled speculation

#### Scenario: Pipeline: Committed talker reply appends atomic kind=talk batch with played_text
- **GIVEN** a completed `CheapEngine` speculation followed by `BrainEvent` with `playback_finished=true` and `played_text="Хорошо, посмотрю."`
- **WHEN** `brain` commits the turn
- **THEN** `journal` holds one atomic batch of `input.received` (`kind="talk"`, `channel="node"`, `node=<node>`, `modality="voice"`), `turn.started`, `model.replied` (`level="cheap"`, content `"Хорошо, посмотрю."`), `turn.finished`, and `answer.delivered`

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

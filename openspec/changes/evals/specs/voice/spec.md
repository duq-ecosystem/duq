## MODIFIED Requirements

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

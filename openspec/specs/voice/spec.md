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

### Requirement: Internal ACP server for duq-voice dual sessions

`P-1` SHALL serve ACP at `DUQ_VOICE_ACP_ADDR` (`:9093`, internal `voice` network only), setting `_meta.duq.eagerPartials = (DUQ_ENGINE == "native")` and routing `level="cheap"` to `Engines[models.Cheap]` over `atomic.Pointer[agent.Snapshot]` and `level="default"` through `internal/channel/voice`.

#### Scenario: Pipeline: Canceled talker speculation leaves zero events in the journal
- **GIVEN** `acpserver` running a `cheap` session where `session/cancel` cancels an in-flight speculation
- **WHEN** `journal.Read` is inspected afterwards
- **THEN** zero events were appended for the canceled speculation

#### Scenario: Pipeline: Committed talker reply appends atomic kind=talk batch with played_text
- **GIVEN** a completed `cheap` voice turn with `_meta.duq.playedText="Хорошо, посмотрю."`
- **WHEN** `acpserver` commits the turn
- **THEN** `journal` holds one atomic batch of `input.received` (`kind="talk"`), `turn.started`, `model.replied` (`level="cheap"`, content `"Хорошо, посмотрю."`), `turn.finished`, and `answer.delivered`

### Requirement: Single node binary handles Linux device voice without a separate daemon

`duq-node` SHALL be the sole binary and systemd service on Linux audio devices, carrying both `NodeService` and full-duplex `NodeVoiceService.Stream` over one gRPC connection.

#### Scenario: Pipeline: PipeWire target resolver rejects missing echo-cancel nodes
- **GIVEN** a host PipeWire node list without `echo-cancel-capture`/`echo-cancel-playback` or `echo-cancel-sink`
- **WHEN** `ResolveTargets` checks available nodes
- **THEN** it returns an error naming the missing PipeWire AEC nodes without opening raw ALSA

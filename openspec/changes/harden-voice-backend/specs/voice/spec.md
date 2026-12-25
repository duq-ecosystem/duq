## ADDED Requirements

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

#### Scenario: Pipeline: Concurrent Converse and BrainCommand serialize without interleaving
- **GIVEN** an active node running a `BrainCommand` playback
- **WHEN** `start_converse` is called concurrently for the same node
- **THEN** `Converse` waits for the per-node lock and emits its frames sequentially after the active playback finishes without interleaved packets

### Requirement: Upstream half-close drains downstream audio in Link.Stream

`Link.Stream` SHALL continue forwarding `AudioDown` frames until `forwardDown` completes when `forwardUp` finishes cleanly on `io.EOF`.

#### Scenario: Pipeline: Upstream EOF drains remaining downstream frames
- **GIVEN** an active `Link.Stream` tunnel where the client sends `CloseSend()` while the server still has `AudioDown` frames to send
- **WHEN** `forwardUp` returns `nil`
- **THEN** `Link.Stream` waits for `forwardDown` to deliver all remaining `AudioDown` frames

# Tasks: voice-industrial-hardening

## Implementation

- [x] Replace hand-rolled Protobuf wire and ConnectRPC streaming framing in `internal/node/host` (`hud_chat.go`, `hud_history.go`) with `clientv1connect.NewClientServiceClient` and `protojson`, and replace custom WebSocket framing in `hud_ws.go` with `github.com/coder/websocket`
- [x] Replace manual backoff in `internal/voice/brain` with `github.com/cenkalti/backoff/v5`, clear uncommitted `pending` turns on stream disconnect, and bound `approvalAnnouncement` with `talkerStepTimeout`
- [x] Replace slice-shifting preroll and custom `isqrt` in `pkg/node` with a fixed-capacity ring buffer, `encoding/binary`, and `math.Sqrt`
- [x] Harden `voice/src/duq_voice` (`StreamHub` connection-scoped `unregister`, `asyncio.Event` stream registration without polling, `collections.deque(maxlen=...)` prerolls, `Settings.barge_in_min_rms`, table-driven Ogg CRC-32, and multi-rate/stereo WAV normalization)
- [x] Propagate `AudioUp.hang_up` -> `BrainEvent.hang_up` across `pkg/node`, `duq-voice`, `internal/voice/brain`, and `internal/channel/node` to immediately stop speaker playback and suppress post-hang-up `Speech.Converse`
- [x] Propagate `AudioUp.client_error` -> `BrainEvent.client_error` -> `telemetry.Collector.RecordNodeError` so mobile and desktop node runtime errors appear in OpenTelemetry `Snapshot` spans and correlated `slog` logs
- [x] Configure standard HTTP/2 gRPC keepalive across node/service links (`cmd/duq`, `cmd/duq-node`, `pkg/node/local`, `duq-voice`) and avoid extending `voiceIdleWindow` on empty-`assistant_text` `HUD_PHASE_IDLE` discards
- [x] Add TPDF-dithered streaming `GtcrnDenoiser` (`gtcrn_simple.onnx`) and single-variable non-VAD noise-floor EMA in `duq-voice` so continuous background music neither locks utterance capture nor falsely interrupts playback across mobile and desktop mic gains

## Production verification

- [ ] Deploy to production, confirm `laptop` auto-upgrades and `Duq HUD` reconnects cleanly, and verify live voice + `ClientService` HUD streaming end-to-end
- [ ] Add clean `TalkerMessages` (~30 interactive turns), `talk`-before-`task` chronology, accurate barge-in `played_text`, `end_call`, active-task call hold, `voice_call` (`CONTROL_RING`/`HUD_PHASE_RINGING`), and honest `send.failed` reporting without automatic Telegram forwarding

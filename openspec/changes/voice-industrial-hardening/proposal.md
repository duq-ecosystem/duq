# Proposal: voice-industrial-hardening

## Why

An end-to-end engineering audit of the `voice` and `duq-node` HUD stack surfaced several hand-rolled protocol/algorithm implementations ("reinvented wheels") and reconnect edge cases:

1. `internal/node/host` (`hud_chat.go`, `hud_history.go`, `hud_ws.go`) hand-rolled binary Protobuf wire encoding/decoding, ConnectRPC 5-byte streaming envelopes, and an RFC 6455 WebSocket server instead of using the generated `clientv1connect.ClientServiceClient` (`connectrpc.com/connect`, `google.golang.org/protobuf`) and `github.com/coder/websocket`.
2. `internal/voice/brain` hand-rolled an exponential backoff loop without jitter instead of `github.com/cenkalti/backoff/v5`, left uncommitted `pending` turns in memory if the `VoiceService.Brain` stream dropped mid-playback, and called `CheapEngine.Step` in `approvalAnnouncement` without `talkerStepTimeout`.
3. `pkg/node` allocated new slice backing arrays on every 20 ms idle wake-word preroll frame and hand-rolled little-endian `int16` decoding and Newton-Raphson `isqrt` instead of a fixed-size ring buffer and `encoding/binary` + `math.Sqrt`.
4. `voice/src/duq_voice` (`grpc_server.py`, `session.py`, `speech.py`) evicted a newly reconnected node stream if the displaced stream's `finally` block ran afterward, polled `while conn is None: await asyncio.sleep(0.005)` instead of awaiting an `asyncio.Event` (`A-18`), trimmed preroll lists manually instead of `collections.deque(maxlen=...)`, used a bit-by-bit Python loop for Ogg CRC-32, and passed stereo or non-16-kHz WAV inputs to GigaAM without downmixing/resampling.

## What Changes

- Replace hand-rolled Protobuf wire and ConnectRPC envelope code in `internal/node/host` (`hud_chat.go`, `hud_history.go`) with the generated `clientv1connect.NewClientServiceClient` + `google.golang.org/protobuf/encoding/protojson`, and replace the custom WebSocket framing in `hud_ws.go` with `github.com/coder/websocket`.
- Replace the manual reconnect loop in `internal/voice/brain` with `github.com/cenkalti/backoff/v5`, clear uncommitted stream-local `pending` turns and `nodeCancels` when a `Brain` stream ends, and bound `approvalAnnouncement` with `talkerStepTimeout`.
- Replace unbounded `preroll` slice shifting and custom `isqrt` in `pkg/node` with a fixed-capacity ring buffer, zeroed queue pops, `encoding/binary`, and `math.Sqrt`.
- Make `StreamHub.register`/`unregister` connection-instance-safe across overlapping reconnects, replace the 5 ms `Stream` registration poll with `asyncio.Event`, use `collections.deque(maxlen=...)` in `BareVoiceSession`, configurable `barge_in_min_rms` in `Settings`, table-driven Ogg CRC-32, and stereo/sample-rate normalization in `decode_wav_pcm`.
- Propagate explicit call hang-up (`AudioUp.hang_up` -> `BrainEvent.hang_up`) end-to-end so `StopListen` immediately flushes local speaker playback, aborts server `play_text` and in-flight `CheapEngine` speculation, and suppresses stale background `ask_agent` `Speech.Converse` wakeups until the next call.
- Forward paired node client errors (`AudioUp.client_error` -> `BrainEvent.client_error` -> `telemetry.Collector.RecordNodeError`) into OpenTelemetry `duq.node.error` spans and correlated `slog` records.
- Configure RFC 7540 HTTP/2 `PING` keepalives across the TLS 1.3 node link (`cmd/duq`, `cmd/duq-node`, `pkg/node/local`) and internal `duq-voice` gRPC link so mobile 5G/LTE CGNAT (~45 s idle timeout) and Wi-Fi NATs never drop standby voice streams, and avoid extending `voiceIdleWindow` on empty-`assistant_text` `HUD_PHASE_IDLE` discards.
- Add streaming neural speech denoising (`GtcrnDenoiser` via `sherpa_onnx.OnlineSpeechDenoiser` on `gtcrn_simple.onnx` with TPDF-dithered PCM16 quantization) and a single-variable non-VAD noise-floor EMA in `BareVoiceSession` so background music and distant chatter do not hold utterances open or falsely trigger barge-in while quiet mobile VoIP speech and barge-in work reliably.

## Impact

- Modified specs: `openspec/specs/voice/spec.md`, `openspec/specs/node-link/spec.md`, `openspec/specs/telemetry/spec.md`
- Touched packages: `proto/duq/voice/v1`, `internal/node/host`, `internal/voice/brain`, `internal/channel/node`, `internal/telemetry`, `pkg/node`, `pkg/node/local`, `voice/src/duq_voice`, `cmd/duq`, `cmd/duq-node`, `go.mod`, `.golangci.yaml`, `AGENTS.md`, `docs/architecture.md`

# Change: Native CGO audio, PipeWire AEC, and ONNX wake-word inside `duq-node`

## Why
Running a separate Python audio daemon (`duq-voice-linux`) alongside `duq-node` duplicates node connectivity, credentials, and lifecycle management. Moving PipeWire WebRTC echo-cancel capture/playback, 20 ms `libopus` framing, and `openWakeWord` ONNX wake-word detection natively into `duq-node` makes `duq-node` the single binary and systemd unit on Linux devices, while fixing a half-open stream bug in `Link.Stream` so nodes reconnect immediately when `duq-voice` (`P-7`) restarts.

## What Changes
- **Fix `Link.Stream` half-close (`internal/nodes/link/link.go`)**: Exit and cancel `upstream` as soon as either `forwardDown` or `forwardUp` terminates, closing the node's stream immediately so idle wake-word nodes detect `P-7` restarts and reconnect automatically.
- **Add pure full-duplex voice session to `internal/node`**: When `Node.Voice != nil`, `NodeService.Info` reports `audio_in=true, audio_out=true, wake_word=true` and `node.Run` maintains a reconnecting `NodeVoiceService.Stream` over the same authenticated `*grpc.ClientConn` (30-frame 600 ms pre-roll, 30s active window, `CONTROL_HOLD`/`RESUME`/`CLEAR`/`START_MIC`, `ack_down_seq` reporting). When `Node.Voice == nil`, `duq-node` remains headless.
- **Add native machine voice adapter `internal/node/voice`**:
  - CGO `dlopen("libopus.so.0")` 16 kHz mono 20 ms VOIP encoder/decoder (zero compile-time `libopus-dev` headers required).
  - `github.com/yalue/onnxruntime_go` streaming `openWakeWord` detector (`melspectrogram.onnx` -> `embedding_model.onnx` -> classifier models).
  - PipeWire WebRTC echo-cancel capture/playback (`pw-cli`, `pw-record`, `pw-play`), failing fast if echo-cancel nodes are missing with zero raw ALSA fallback.
- **Wire `cmd/duq-node` and build**: Add optional `DUQ_NODE_WAKE_DIR`, `DUQ_NODE_WAKE_THRESHOLD`, and `DUQ_NODE_ONNX_LIB` env vars; keep `CGO_ENABLED=0` for `./cmd/duq` and enable `CGO_ENABLED=1` for `./cmd/duq-node` in `Dockerfile` and `.github/workflows/ci.yaml`.

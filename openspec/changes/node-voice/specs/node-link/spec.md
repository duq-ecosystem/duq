## ADDED Requirements

### Requirement: Link closes node audio stream when P-7 closes upstream

When `P-7` (`VoiceService.Stream`) closes or errors on its side of `NodeVoiceService.Stream`, `link.Link` SHALL immediately cancel the proxy context and return from `Stream` so the node detects the disconnect without waiting for an uplink frame.

#### Scenario: Pipeline: NodeVoiceService closes node stream when P-7 closes upstream
- **GIVEN** an authenticated node holding an open, idle `NodeVoiceService.Stream`
- **WHEN** `P-7` closes its upstream `VoiceService.Stream`
- **THEN** the node's `Stream.Recv()` returns an error immediately without waiting for the node to send an `AudioUp` frame

### Requirement: duq-node natively runs PipeWire AEC audio, Opus, and ONNX wake-word when configured

When `DUQ_NODE_WAKE_DIR` is non-empty, `duq-node` SHALL require PipeWire AEC devices, load `libopus.so.0` and ONNX wake-word models, report `audio_in=true`, `audio_out=true`, and `wake_word=true` in `NodeService.Info`, and maintain `NodeVoiceService.Stream` with pre-roll, 30s active window, `CONTROL_HOLD`/`RESUME`/`CLEAR`/`START_MIC`, and `ack_down_seq`. When `DUQ_NODE_WAKE_DIR` is empty, `duq-node` SHALL run headless with zero audio dependencies.

#### Scenario: Pipeline: Node reports voice capabilities and handles wake-word and barge-in controls
- **GIVEN** a `node.Node` configured with a `Voice` device joined to `link.Link`
- **WHEN** the core calls `NodeService.Info`, the wake detector triggers, and the server sends `CONTROL_HOLD`, `CONTROL_RESUME`, `CONTROL_CLEAR`, and `CONTROL_START_MIC`
- **THEN** `InfoResponse` reports `audio_in=true`, `audio_out=true`, and `wake_word=true`, the node flushes its pre-roll buffer with `wake_score > 0`, and `CONTROL_CLEAR` flushes the player immediately

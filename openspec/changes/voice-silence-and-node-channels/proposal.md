# Change: Voice Silence (`NO_REPLY` / `CONTROL_STOP_MIC`), Wake Speech Evidence, & Per-Node Channels

## Why

1. When `CheapEngine` replied with the silence marker `NO_REPLY` during a live voice session, `internal/voice/brain` did not filter it through `agent.Visible`, causing `duq-voice` to speak `"NO_REPLY"` aloud and reset the node's 30-second open-mic window in an infinite loop.
2. `Agent.CommitTalk` also wrote synthetic placeholder strings (`[interrupted]`, `[delegated to agent]`) into the journal, and `internal/node/voice/wake.go` lacked speech-energy `WakeEvidence` gating.
3. `ClientService.GetStatus` exposed the internal `"node"` multiplexer instead of per-device channels (`node/<name>`) for voice-capable nodes.

## What Changes

- Add `CONTROL_STOP_MIC = 5` to `duq.voice.v1.Control` and `bool stop_mic = 4` to `BrainCommand` in `proto/duq/voice/v1/voice.proto`.
- Export `agent.Visible` in `internal/agent/silence.go` (preserving single-file encapsulation of `NO_REPLY`) and remove synthetic placeholders from `Agent.CommitTalk`.
- Update `internal/voice/brain` to filter talker replies via `agent.Visible`, send `BrainCommand{StopMic: true}` on silent non-delegated turns without TTS or journal rows, and carry 0-ms barge-in user prefixes forward for up to 10s.
- Update `duq-voice` (`session.py`, `grpc_server.py`) to handle `stop_mic` by resetting utterance state and emitting `CONTROL_STOP_MIC`, and remove unused `SpeculationGate`.
- Update `internal/node` (`voice.go`, `voice/wake.go`) to handle `CONTROL_STOP_MIC`, tighten idle window to `15s`, and require speech-energy `WakeEvidence` (>=4 voiced 80-ms steps with RMS >= 200 in 16-step window) for wake-word hits.
- Expand `"node"` in `cmd/duq/client_status.go` into `node/<name>` for voice-capable paired nodes and format 40-char node revision hashes in `web/src/App.tsx` as 8-char short SHAs.

## Impact

- `proto/duq/voice/v1/voice.proto`, `internal/gen/duq/voice/v1/`, `voice/src/duq_voice/gen/duq/voice/v1/`
- `internal/agent/`, `internal/voice/brain/`, `internal/node/`, `internal/node/voice/`
- `voice/src/duq_voice/`, `voice/tests/`
- `cmd/duq/client_status.go`, `web/src/App.tsx`

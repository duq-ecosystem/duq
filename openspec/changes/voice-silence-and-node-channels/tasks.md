## Implementation

- [x] Update `proto/duq/voice/v1/voice.proto` (`CONTROL_STOP_MIC`, `BrainCommand.stop_mic`) and regenerate Go + Python bindings
- [x] Export `agent.Visible` and remove placeholder strings from `Agent.CommitTalk`
- [x] Filter talker replies in `internal/voice/brain`, send `stop_mic`, and carry 0-ms barge-in user prefix
- [x] Handle `stop_mic` in `duq-voice` and remove unused `SpeculationGate`
- [x] Handle `CONTROL_STOP_MIC`, tighten `voiceIdleWindow` to 15s, and add `WakeEvidence` in `internal/node`
- [x] Expand `node/<name>` voice channels in `cmd/duq/client_status.go` and format node versions in `web/src/App.tsx`

## Production

- [ ] Verified live on production (`159.195.210.233`) and laptop `duq-node`

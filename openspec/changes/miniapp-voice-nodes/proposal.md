# Change: Live Voice Service Health and Paired Nodes in Mini App

## Why

The Mini App currently displays a static `Voice: Enabled` / `Off` label derived only from `DUQ_VOICE_ADDR != ""`, without showing whether `duq-voice` is actually healthy or which paired `duq-node` devices are currently online and voice-capable.

## What Changes

- Extend `ClientService.GetStatus` (`GetStatusResponse` in `proto/duq/client/v1/client.proto`) with `voice_healthy` (real-time gRPC health of `duq-voice`) and `repeated NodeStatus nodes` (persisted paired nodes merged with live reverse tunnels).
- Add `Link.Connected()` in `internal/nodes/link` to report currently connected node tunnels in O(N) memory.
- Update `internal/client` and `cmd/duq/client_status.go` to probe `duq.voice.v1.VoiceService` gRPC health and merge `nodes.Store.List` with live connected tunnels.
- Update `HomeScreen` and `SystemScreen` in `web/src/App.tsx` to display live voice health (`Healthy` / `Down` / `Off`) and node status cleanly without clutter.
- Harden `Agent.CommitTalk` and `Brain.commitPlayback` against empty `playedText` / `userText` edge cases.

## Impact

- `proto/duq/client/v1/client.proto`, `internal/gen/duq/client/v1/`, `web/src/gen/duq/client/v1/`
- `internal/nodes/link/`, `internal/client/`, `cmd/duq/`
- `web/src/App.tsx`, `web/src/App.test.tsx`
- `internal/agent/agent.go`, `internal/voice/brain/brain.go`

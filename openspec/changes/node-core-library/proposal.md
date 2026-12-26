# Change: Shared Node Core Library and On-Demand Call Voice Mode

## Why
Currently `internal/node` holds the core node application for desktop (`cmd/duq-node`) while `pkg/nodemobile` wraps it separately for Android (`duq-android`). Because of that split, newly added node capabilities (`Direct`, `Actions`) reached desktop nodes without reaching mobile, and `voiceSession` keeps `Recorder.Capture` running continuously when `Wake == nil`, draining battery on mobile devices even while idle.

## What Changes
- Move all platform-agnostic node logic from `internal/node` into an exported library `pkg/node` (retiring `internal/node/*.go` and `pkg/nodemobile`).
- Provide `pkg/node/local` for shared local filesystem (`NewFiles`), local device actions (`NewActions`), and SPKI-pinned TLS client credentials (`ClientCredentials`) over `internal/node/host` and `internal/tunnel/tls`.
- Keep `pkg/node` free of `os`, `os/exec`, `net`, `net/http`, and `syscall` (`A-3`), exposing platform interfaces (`FileStore`, `DirectTransfer`, `ActionRunner`, `Voice`, `TellReady`, `ReplaceExecutable`, `OnHud`) used identically by `cmd/duq-node` (Linux/Windows) and `duq-android`.
- Add on-demand call lifecycle to `pkg/node` voice sessions when `Wake == nil`: in idle, only the control stream `NodeVoiceService.Stream` stays open (`Recorder.Capture` is not called and `0` Opus frames are sent); capture opens only when a call starts (`CONTROL_START_MIC`, downlink `AudioDown` audio, or `VoiceController.TriggerListen`) and closes immediately on `CONTROL_STOP_MIC`, `VoiceController.StopListen`, stream drop, or idle timeout, notifying the platform via `Voice.OnActive(bool)`.

## Impact
- **Capabilities modified:** `architecture`, `node-link`, `node-device-actions`, `node-file-transfer`, `node-lan-direct`
- **Packages affected:** `pkg/node`, `pkg/node/local`, `cmd/duq-node`, `internal/node/voice`, `.golangci.yaml`, `.github/workflows/ci.yaml`, `docs/architecture.md`, `AGENTS.md`

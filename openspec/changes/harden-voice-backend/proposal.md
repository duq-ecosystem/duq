## Why

An end-to-end audit of the unified voice backend revealed six concurrency, protocol, and CI/CD reliability issues that synthetic happy-path checks missed:

1. `PipeWirePlayer.flushLocked()` returns `*exec.ExitError` (`signal: killed`) when sending `SIGKILL` to `pw-play`, causing `recvLoop` to drop the `NodeVoiceService.Stream` gRPC connection on every real barge-in on Linux.
2. `voiceSession.runOnce()` does not reset per-connection `epoch`, `seq`, `ackDownSeq`, or queues on reconnect, so after a barge-in (`epoch >= 2`) followed by a server restart, the reconnected node drops all `epoch=1` downstream audio forever.
3. While a `Default` main-agent turn is executing (`tr.step`), `CommitTalk` does not update `Agent.Snapshot()` immediately (causing talker amnesia), and `CommitTalk`'s wake-up causes `joining.offer` to exit early on `kindTalk`, breaking `message-joins-turn` for active channels.
4. `BareVoiceSession._commit_barge_in()` leaves `_playing=True` until `play_text` wakes up, runs ONNX inference synchronously on the `asyncio` event loop, and `StreamHub.start_converse` vs `play_brain_command` can interleave Opus frames without per-node serialization.
5. `Link.Stream` cancels downstream forwarding as soon as upstream sends `io.EOF` (half-close), truncating in-flight `AudioDown` frames.
6. Docker image builds in `ci.yaml` copy ~700 MB Go caches as image layers and re-run `uv python install` + `uv sync` on every build, pushing `release` (`Deploy`) over the 2-minute limit.

## What Changes

- Ignore intentional `SIGKILL`/closed-pipe errors in `PipeWirePlayer.flushLocked()`, `WritePCM()`, and `procReader.Close()`.
- Reset per-connection `voiceSession` protocol counters (`epoch=1`, `seq=0`, `ackDownSeq=0`, queues) at the start of `runOnce()`.
- Maintain a lock-protected `pendingTalks` overlay in `agent.ledger` updated immediately by `CommitTalk`, and ignore `kindTalk` turns in `joining.join` / `joining.arrived`.
- Add per-node `play_lock`, immediate `_playing = False` in `_commit_barge_in()`, and `asyncio.to_thread` clause-pipelined synthesis/recognition in `duq-voice`.
- Drain `downErr` cleanly on upstream `io.EOF` in `Link.Stream`.
- Replace `target "builder"` `COPY` layers and repeated `uv` installs in `Dockerfile` and `.github/workflows/ci.yaml` with BuildKit context mounts and prebuilt Python venv cache so PR and `release` finish well under 2 minutes.

## Impact

- `internal/node/voice/pipewire.go`, `internal/node/voice.go`
- `internal/agent/ledger.go`, `internal/agent/agent.go`, `internal/agent/joining.go`
- `internal/nodes/link/link.go`
- `voice/src/duq_voice/session.py`, `voice/src/duq_voice/grpc_server.py`
- `Dockerfile`, `.github/workflows/ci.yaml`

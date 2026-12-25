## 1. Node Audio & Stream Lifecycle

- [x] Ignore intentional `SIGKILL` and closed-pipe errors in `PipeWirePlayer.flushLocked()`, `WritePCM()`, and `procReader.Close()`, with unit tests.
- [x] Reset per-connection `voiceSession` protocol state (`epoch`, `seq`, `ackDownSeq`, `held`, `queue`, `preroll`) at the start of `runOnce()`, with unit test for reconnect after barge-in.
- [x] Drain `downErr` on upstream `io.EOF` in `Link.Stream`, with unit test.

## 2. Core Talk Snapshot & Joining Isolation

- [x] Add lock-protected `pendingTalks` overlay in `agent.ledger` updated synchronously by `CommitTalk` and reconciled on `refresh`, plus unit test with `-race` during a blocked `Default` turn.
- [x] Skip `kindTalk` turns in `joining.join` and `joining.arrived` so `CommitTalk` does not abort active `message-joins-turn` offering.

## 3. Python Speech Service & CI/CD Speed

- [x] Add per-node `play_lock`, immediate `_playing = False` on barge-in commit, and `asyncio.to_thread` clause-pipelined synthesis/recognition in `duq-voice`, with unit tests.
- [x] Optimize `Dockerfile` and `.github/workflows/ci.yaml` (`image-cache` context mounts and prebuilt Python venv cache) so `tests (compose)` and `release` finish under 2 minutes.

## 4. Verification & Deployment

- [x] Run Go `-race` tests, `golangci-lint`, `pytest`, and `openspec validate`.
- [ ] Merge PR, verify `<2m` `master` `release` deploy on production `159.195.210.233`, rebuild laptop `duq-node`, and run live barge-in + reconnect + concurrent talker/agent stress tests.

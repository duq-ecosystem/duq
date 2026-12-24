## 1. Fix `Link.Stream` half-close
- [x] 1.1 Add failing Pipeline test in `internal/nodes/link/voice_test.go` for upstream `P-7` close terminating `NodeVoiceService.Stream` immediately.
- [x] 1.2 Fix `Link.Stream` in `internal/nodes/link/link.go` so `forwardDown` exit cancels `ctx` and returns immediately.

## 2. Node application voice loop (`internal/node`)
- [x] 2.1 Add failing tests in `internal/node/voice_test.go` for capability reporting (`audio_in/audio_out/wake_word`), pre-roll + wake trigger, `CONTROL_HOLD`/`RESUME`/`CLEAR`/`START_MIC`, and reconnect after `P-7` restart.
- [x] 2.2 Implement `internal/node/voice.go` and update `internal/node/node.go` to green.

## 3. Native machine voice adapter (`internal/node/voice`) & wiring
- [x] 3.1 Implement `opus.go` (`dlopen("libopus.so.0")`), `wake.go` (`yalue/onnxruntime_go`), and `pipewire.go` (PipeWire AEC target check, `pw-record`, `pw-play` process-group flush) with unit tests.
- [x] 3.2 Wire `cmd/duq-node`, update `.golangci.yaml`, `AGENTS.md`, `Dockerfile`, and `.github/workflows/ci.yaml`.

## 4. Verification & deployment
- [ ] 4.1 Run `golangci-lint`, `govulncheck`, `go test -race`, and `openspec validate --all --strict`.
- [ ] 4.2 Merge PR with green <2m CI, deploy to prod and laptop, and verify live `Converse`, wake-word, barge-in, and standalone ACP.

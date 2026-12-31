## 1. Split Wake-Word & Implement CGO-Free Windows OrtApi Runner

- [x] 1.1 Extract shared `Config` and audio framing constants into `internal/node/voice/config.go`, keep pure-Go `WakeWord` DSP and ring buffers in `wake.go` (`(linux && cgo) || (windows && amd64)`), and move `yalue/onnxruntime_go` bindings into `wake_ort_cgo.go` (`linux && cgo`).
- [x] 1.2 Implement CGO-free `OrtApi` C-API vtable runner in `internal/node/voice/ort_abi.go` and Windows DLL loader in `internal/node/voice/wake_ort_windows.go` (`windows && amd64`) with `GetApi(17..14)` fallback, UTF-16 session paths, and dynamic tensor input/output name lookup.

## 2. CGO-Free Windows Opus Codec & Native WASAPI Communications Audio

- [x] 2.1 Implement pure-Go `OpusDLLCodec` and DLL path resolver (`ResolveWindowsOpusPaths`) in `internal/node/voice/opus_abi.go` with Win32 `syscall.LoadDLL` / `syscall.SyscallN` bindings in `internal/node/voice/opus_windows.go` (`windows && amd64`).
- [x] 2.2 Implement Win32 COM WASAPI `WasapiRecorder` and `WasapiPlayer` (`AudioCategory_Communications`, `AUTOCONVERTPCM | SRC_DEFAULT_QUALITY`, 16 kHz mono s16le `WAVEFORMATEX`, silent-flag zero-fill, `AUDCLNT_E_DEVICE_INVALIDATED` recovery, and `Stop`+`Reset`+`Start` barge-in `Flush`) in `internal/node/voice/wasapi_abi.go` and `internal/node/voice/wasapi_windows.go`, and wire `Open` in `internal/node/voice/voice_windows.go` (updating `voice_stub.go` and `voice_stub_test.go` build tags).

## 3. Windows PowerShell Node Installer & Unit Tests

- [x] 3.1 Update `windowsInstallScriptTemplate` in `internal/nodes/manager/script.go` (and `manager_test.go`) to extract `wake` models from `voice-assets.tar.gz`, download and SHA-256-verify `onnxruntime.dll` (`Microsoft.ML.OnnxRuntime/1.20.1`) and `opus.dll` (`DSharpPlus.Natives.Opus/1.6.1.34`), and write `DUQ_NODE_WAKE_DIR`, `DUQ_NODE_WAKE_THRESHOLD=0.5`, and `DUQ_NODE_ONNX_LIB`.
- [x] 3.2 Add comprehensive unit tests (`internal/node/voice/windows_abi_test.go`) covering all `Pipeline:` scenarios, error paths, vtable offsets, and cross-OS builds/linters (`openspec validate --all --strict`, `go test -race`, `GOOS=windows GOARCH=amd64 go build` & `golangci-lint`).
- [x] 3.3 Implement stutter-free rolling double-talk barge-in (`verify_barge_in`, 2.0 s rolling `_speech_pcm`, `_utt_barge_verified`, zero `CONTROL_HOLD`/`CONTROL_RESUME`) and `HUD_PHASE_THINKING` / pre-playback `_utt_pcm` protection in `voice/src/duq_voice/{speaker,__main__,grpc_server,session}.py`.
- [x] 3.4 Implement desktop two-tone incoming call ringtone in `playLoop` (`pkg/node/ringtone.go`, `pkg/node/voice.go`), `s.ringing` wake/expiry protection, `HudServer.Publish` ringing reveal (`internal/node/host/hud.go`), and Duck HUD ringing glow/pulse CSS (`internal/node/host/ui/styles.css`).
- [x] 3.5 Suppress post-`end_call` uninvited voice speech and `"Working…"` lease reopen in `internal/voice/brain/brain.go`.
- [x] 3.6 Expose node-authenticated `GET /node-voice-assets.tar.gz` (`cmd/duq/{core,node_install}.go`), implement pure-Go `EnsureWindowsVoiceAssets` (`internal/node/voice/bootstrap.go`), and wire `openNodeVoice` auto-bootstrap on `windows/amd64` (`cmd/duq-node/{node,outside}.go`).
- [x] 3.7 Persist confirmed desktop calls for 5 minutes via `callConfirmed` + monotonic `extendWindowLocked` (`pkg/node/voice.go`), clear stale `AgentText` and evict queued `MicLevel` snapshots on `"listening"` HUD barge-in transitions (`internal/node/host/hud.go`, `ui/app.js`), and raise default speech/barge RMS floors (`450.0` / `900.0`) with adaptive `0.38 * _owner_rms_ema` gating, 400 ms (`12800` B) + 160 ms concurrent barge verification/STT probes, preroll-free speaker verification, foreign burst lockout, and `0.55` relative-RMS near-field isolation (`voice/src/duq_voice/{config,session,speaker}.py`).

## Production verification

- [ ] 4.1 Open PR, pass all CI checks within `<= 3m00s`, merge to `master`, deploy to production, and verify `/node-install/<token>/install.ps1` and `duq-node-windows-amd64.exe` serving on live prod.

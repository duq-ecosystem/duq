# Proposal: Windows Native WASAPI Audio, Opus, and Wake-Word Without CGO

## Why

`duq-node-windows-amd64.exe` is cross-compiled from Linux with `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`, which previously caused `internal/node/voice` to fall through to `voice_stub.go` (`"voice: native audio requires linux and cgo"`). As a result, paired Windows desktop and laptop nodes had no native microphone capture, speaker playback, Opus framing, or local `openWakeWord` detection despite having the Win32 tray and WebView2 Duck HUD.

## What Changes

- **OS-Agnostic Wake-Word Core + CGO-Free Windows ONNX Runtime (`internal/node/voice`):** Split `wake.go` into pure-Go `WakeWord` DSP/ring-buffer logic (`wake.go`), the Linux CGO `yalue/onnxruntime_go` adapter (`wake_ort_cgo.go`), and a CGO-free Windows `x64` ONNX Runtime C-API vtable runner (`ort_abi.go`, `wake_ort_windows.go`) loading `onnxruntime.dll` via `syscall.LoadDLL` (`OrtGetApiBase` -> `GetApi(17..14)`) with UTF-16 model paths and dynamic input/output tensor name inspection.
- **CGO-Free Windows Opus Codec (`internal/node/voice`):** Bind `opus.dll` (`opus_encoder_create`, `opus_encode`, `opus_encoder_destroy`, `opus_decoder_create`, `opus_decode`, `opus_decoder_destroy`) via `syscall.LoadDLL` and `syscall.SyscallN` (`opus_abi.go`, `opus_windows.go`), searching `filepath.Dir(onnxLib)`, the executable directory, and `PATH`.
- **Native Win32 COM WASAPI Communications Audio (`internal/node/voice`):** Implement `WasapiRecorder` and `WasapiPlayer` (`wasapi_abi.go`, `wasapi_windows.go`) using pure-Go Win32 COM (`IMMDeviceEnumerator`, `IAudioClient2` with `AudioCategory_Communications` for built-in Windows Voice Clarity / AEC / Noise Suppression, `AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM | AUDCLNT_STREAMFLAGS_SRC_DEFAULT_QUALITY` at 16 kHz mono s16le, `IAudioCaptureClient` with `AUDCLNT_BUFFERFLAGS_SILENT` zero-fill, `IAudioRenderClient` with instant `Stop`+`Reset`+`Start` barge-in `Flush`, and `AUDCLNT_E_DEVICE_INVALIDATED` endpoint recovery), wired through `Open` in `voice_windows.go`.
- **Windows PowerShell & Zero-Touch OTA Voice Asset Provisioning (`internal/nodes/manager`, `cmd/duq`, `internal/node/voice`, `cmd/duq-node`):** Update `WindowsScript` (`windowsInstallScriptTemplate`) to provision `%LOCALAPPDATA%\Duq\voice` on fresh installs, expose node-authenticated `GET /node-voice-assets.tar.gz` on `cmd/duq`, and add `EnsureWindowsVoiceAssets` (`internal/node/voice/bootstrap.go`) + `openNodeVoice` (`cmd/duq-node/node.go`) so already-paired `windows/amd64` nodes without `DUQ_NODE_WAKE_DIR` auto-bootstrap `wake/*.onnx` and SHA-256-verified `onnxruntime.dll` (`1.20.1`) and `opus.dll` (`1.6.1.34`) on startup.
- **Rolling Double-Talk Barge-In & `Thinking` HUD Protection (`voice/`):** Remove unverified `CONTROL_HOLD` / `CONTROL_RESUME` TTS playback pauses, raise default `DUQ_VOICE_SPEECH_MIN_RMS` (`450.0`) and `DUQ_VOICE_BARGE_IN_MIN_RMS` (`900.0`) with adaptive owner-RMS gating (`max(barge_in_min_rms, 0.38 * _owner_rms_ema)`), exclude pre-onset preroll from double-talk and utterance speaker verification while keeping preroll for STT, cap continuous foreign barge probes, add `0.55` relative-RMS near-field isolation in `SherpaSpeakerVerifier`, clear stale pre-playback `_utt_pcm`, and protect `HUD_PHASE_THINKING`.
- **Desktop Incoming Call Ringtone, Confirmed Call Persistence & Post-`end_call` Speech Suppression (`pkg/node`, `internal/node/host`, `internal/voice/brain`):** Synthesize and pace an audible 16 kHz two-tone desktop ringtone chime inside `playLoop`, shield `s.ringing` from prior stream window expiry and background wake-word triggers, track `callConfirmed` with monotonic `extendWindowLocked` so confirmed desktop calls persist for the full 5-minute safety window and `HUD_PHASE_LISTENING` never shortens `HUD_PHASE_THINKING`, always reveal and pulse Duck HUD on incoming ring, and suppress post-`end_call` uninvited `Speech.Converse` (`OnHangUp` + no `"Working…"` lease reopen).

## Capabilities

### Modified Capabilities
- `voice`: Native CGO-free Windows (`windows/amd64`) WASAPI communications capture/playback, `opus.dll` framing, `onnxruntime.dll` `OrtApi` wake-word inference, zero-touch Windows OTA voice auto-bootstrap, stutter-free rolling double-talk barge-in, `Thinking` HUD protection, audible desktop ringtone chime, and post-`end_call` speech suppression.

## Impact

- `internal/node/voice/{bootstrap,config,wake,wake_ort_cgo,wake_ort_windows,ort_abi,opus,opus_abi,opus_windows,wasapi_abi,wasapi_windows,voice,voice_windows,voice_stub}.go`
- `cmd/duq/{core,node_install}.go`, `cmd/duq-node/{node,outside}.go`
- `pkg/node/{ringtone,voice,hud_state}.go`, `internal/node/host/{hud.go,ui/app.js,ui/styles.css}`
- `internal/voice/brain/brain.go`
- `voice/src/duq_voice/{__main__,config,grpc_server,session,speaker}.py`
- `internal/nodes/manager/{script,manager_test}.go`
- `AGENTS.md`

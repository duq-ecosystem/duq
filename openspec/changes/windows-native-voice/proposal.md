# Proposal: Windows Native WASAPI Audio, Opus, and Wake-Word Without CGO

## Why

`duq-node-windows-amd64.exe` is cross-compiled from Linux with `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`, which previously caused `internal/node/voice` to fall through to `voice_stub.go` (`"voice: native audio requires linux and cgo"`). As a result, paired Windows desktop and laptop nodes had no native microphone capture, speaker playback, Opus framing, or local `openWakeWord` detection despite having the Win32 tray and WebView2 Duck HUD.

## What Changes

- **OS-Agnostic Wake-Word Core + CGO-Free Windows ONNX Runtime (`internal/node/voice`):** Split `wake.go` into pure-Go `WakeWord` DSP/ring-buffer logic (`wake.go`), the Linux CGO `yalue/onnxruntime_go` adapter (`wake_ort_cgo.go`), and a CGO-free Windows `x64` ONNX Runtime C-API vtable runner (`ort_abi.go`, `wake_ort_windows.go`) loading `onnxruntime.dll` via `syscall.LoadDLL` (`OrtGetApiBase` -> `GetApi(17..14)`) with UTF-16 model paths and dynamic input/output tensor name inspection.
- **CGO-Free Windows Opus Codec (`internal/node/voice`):** Bind `opus.dll` (`opus_encoder_create`, `opus_encode`, `opus_encoder_destroy`, `opus_decoder_create`, `opus_decode`, `opus_decoder_destroy`) via `syscall.LoadDLL` and `syscall.SyscallN` (`opus_abi.go`, `opus_windows.go`), searching `filepath.Dir(onnxLib)`, the executable directory, and `PATH`.
- **Native Win32 COM WASAPI Communications Audio (`internal/node/voice`):** Implement `WasapiRecorder` and `WasapiPlayer` (`wasapi_abi.go`, `wasapi_windows.go`) using pure-Go Win32 COM (`IMMDeviceEnumerator`, `IAudioClient2` with `AudioCategory_Communications` for built-in Windows Voice Clarity / AEC / Noise Suppression, `AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM | AUDCLNT_STREAMFLAGS_SRC_DEFAULT_QUALITY` at 16 kHz mono s16le, `IAudioCaptureClient` with `AUDCLNT_BUFFERFLAGS_SILENT` zero-fill, `IAudioRenderClient` with instant `Stop`+`Reset`+`Start` barge-in `Flush`, and `AUDCLNT_E_DEVICE_INVALIDATED` endpoint recovery), wired through `Open` in `voice_windows.go`.
- **Windows PowerShell Voice Asset Provisioning (`internal/nodes/manager`):** Update `WindowsScript` (`windowsInstallScriptTemplate`) to provision `%LOCALAPPDATA%\Duq\voice`, extract `wake/*.onnx` from `/node-install/<token>/voice-assets.tar.gz` via `tar.exe -xzf`, download and SHA-256-verify official `x64` `onnxruntime.dll` (`Microsoft.ML.OnnxRuntime` `1.20.1`) and `opus.dll` (`DSharpPlus.Natives.Opus` `1.6.1.34`), and emit `DUQ_NODE_WAKE_DIR`, `DUQ_NODE_WAKE_THRESHOLD=0.5`, and `DUQ_NODE_ONNX_LIB` into the node `.env`.

## Capabilities

### Modified Capabilities
- `voice`: Native CGO-free Windows (`windows/amd64`) WASAPI communications capture/playback, `opus.dll` framing, `onnxruntime.dll` `OrtApi` wake-word inference, and SHA-256-verified PowerShell installer provisioning.

## Impact

- `internal/node/voice/{config,wake,wake_ort_cgo,wake_ort_windows,ort_abi,opus,opus_abi,opus_windows,wasapi_abi,wasapi_windows,voice,voice_windows,voice_stub}.go`
- `internal/nodes/manager/{script,manager_test}.go`
- `AGENTS.md`

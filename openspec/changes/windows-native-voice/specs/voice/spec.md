## ADDED Requirements

### Requirement: CGO-free Windows native WASAPI communications audio, Opus DLL codec, and OrtApi wake-word
On `windows/amd64` (`CGO_ENABLED=0`), `internal/node/voice.Open` SHALL wire Win32 COM WASAPI audio (`WasapiRecorder` and `WasapiPlayer` with `IAudioClient2` `AudioCategory_Communications`, `AUTOCONVERTPCM | SRC_DEFAULT_QUALITY` at 16 kHz mono s16le, silent-flag zero-fill, and `Stop`+`Reset`+`Start` flush), `opus.dll` framing, and `onnxruntime.dll` `OrtApi` `openWakeWord` inference. `Manager.WindowsScript` SHALL provision `wake` models and SHA-256-verified `onnxruntime.dll` and `opus.dll`.

#### Scenario: Pipeline: Windows OrtApi runner initializes UTF-16 sessions and executes openWakeWord tensors
- **GIVEN** an `OrtAPIRunner` backed by a fake `OrtApiBase` / `OrtApi` vtable supporting API version fallback (`17` down to `14`)
- **WHEN** `NewOrtAPIRunner` loads `melspectrogram.onnx`, `embedding_model.onnx`, and wake classifier models and executes `RunMel`, `RunEmbedding`, `RunClassifiers`, and `Close`
- **THEN** it passes UTF-16 model paths to `CreateSession`, queries dynamic input/output names via `OrtAllocator`, runs float32 tensors cleanly, formats `OrtStatus` errors via `GetErrorMessage` + `ReleaseStatus`, and releases all sessions, memory info, options, and env handles

#### Scenario: Pipeline: CGO-free Windows Opus DLL codec frames 20ms 16kHz PCM and resolves DLL search paths
- **GIVEN** `ResolveWindowsOpusPaths` and an `OpusDLLCodec` bound to fake `opus_*` procedures
- **WHEN** `ResolveWindowsOpusPaths` resolves search candidates and `Encode`, `Decode`, and `Close` run on 640-byte PCM frames and error codes
- **THEN** candidate resolution prioritizes `filepath.Dir(onnxLib)`, executable directory, and `"opus.dll"`, valid 20 ms frames round-trip, signed 32-bit negative C return codes surface errors without slice bounds panics, and `Close` destroys encoder and decoder handles

#### Scenario: Pipeline: Windows WASAPI communications audio streams 16kHz mono PCM, zero-fills silent packets, and flushes on barge-in
- **GIVEN** `WasapiRecorder` and `WasapiPlayer` backed by fake Win32 COM `IMMDeviceEnumerator`, `IMMDevice`, `IAudioClient2`, `IAudioCaptureClient`, and `IAudioRenderClient` vtables
- **WHEN** `Capture` reads normal and `AUDCLNT_BUFFERFLAGS_SILENT` packets and `WritePCM` writes PCM chunks across padding checks, `AUDCLNT_E_DEVICE_INVALIDATED` recovery, and `Flush`
- **THEN** both streams configure `AudioCategory_Communications` (`cbSize=16`) and 16 kHz mono 16-bit `WAVEFORMATEX` with `AUTOCONVERTPCM | SRC_DEFAULT_QUALITY`, silent packets emit zero-filled PCM, `WritePCM` respects available buffer padding and recovers from invalidated endpoints, and `Flush` invokes `Stop`, `Reset`, and `Start`

#### Scenario: Pipeline: Windows PowerShell node installer provisions SHA-256 verified ONNX Runtime, Opus DLL, and wake models
- **GIVEN** a `nodes/manager.Manager` with an active invite token
- **WHEN** `WindowsScript` renders `install.ps1`
- **THEN** the script provisions `Duq\voice`, extracts `wake` models from `/node-install/<token>/voice-assets.tar.gz` via `tar.exe -xzf`, downloads and SHA-256-verifies `onnxruntime.dll` and `opus.dll`, and writes `DUQ_NODE_WAKE_DIR`, `DUQ_NODE_WAKE_THRESHOLD=0.5`, and `DUQ_NODE_ONNX_LIB` when voice setup succeeds

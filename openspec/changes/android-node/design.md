# Design: android-node

## Architecture

1. **Separate Android Repository & CI/CD:**
   - The Android application (`ai.duq.node`), Kotlin audio/foreground-service shell, `gomobile` composition root (`go-bridge/`), and Gradle/APK release pipeline reside in `duq-ecosystem/duq-android` with an independent `.github/workflows/ci.yaml`.
   - `duq-ecosystem/duq` keeps its single `.github/workflows/ci.yaml` and 3-minute deadline untouched.
2. **Protocol Reuse via `pkg/nodemobile`:**
   - `pkg/nodemobile` exports `ClientCredentials`, `ParseInvite`, `Claim`, `NewFiles`, `AudioBridge`, `StatusListener`, `Config`, and `Session` (`Start`, `Stop`, `Wait`, `TriggerListen`, `StopListen`, `SetMuted`, `ToggleMute`, `Muted`).
   - Following `A-2`, `pkg/nodemobile` never opens network connections or HTTP transports itself; the caller injects `grpc.ClientConnInterface` and an HTTP request executor.
   - `NewFiles(root)` wraps `host.LocalFiles{}` and resolves relative paths inside `root` while rejecting `..` path traversal outside `root`.
3. **Android Pairing & Versioning:**
   - `GET /node-install/{token}/android` checks `ValidInvite` without consuming the invite and renders a dark-themed HTML page with the APK download link (`https://github.com/duq-ecosystem/duq-android/releases/download/edge/duq-node.apk`) and a `duq://pair?origin=...&token=...` button.
   - Android nodes report revision `"android-<rev>"`, so `nodes.Manager` sets `Upgradable: false` and `link.Link` skips binary `Upgrade` RPCs.

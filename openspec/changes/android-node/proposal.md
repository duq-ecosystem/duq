# Change: android-node

## Why

Duq runs on the owner's Linux and Windows computers, but mobile access still lacks a paired Android node for background voice, file access, and one-tap pairing. Adding Android support directly into `duq`'s repository CI would break the strict 3-minute CI/CD rule because Android Gradle, NDK, and `gomobile` builds take longer. Therefore, the Android app must live in its own repository (`duq-ecosystem/duq-android`) with its own separate CI/CD, while `duq` provides a thin exported bridge (`pkg/nodemobile`), an Android pairing page and deep-link, and version handling for `android-*` nodes.

## What Changes

- **Exported mobile bridge (`pkg/nodemobile`):** Expose a minimal, `gomobile`-friendly adapter over `internal/node`, `internal/node/host` (`LocalFiles`), `internal/nodes`, and `internal/tunnel/tls` with strict `depguard` boundaries in `.golangci.yaml` and unit tests.
- **Android pairing & deep-link:** Add `android_install_url` (`GET /node-install/{token}/android`) and `android_pair_url` (`duq://pair?origin=...&token=...`) to `nodes.InviteOffer`, `CreateNodeInviteResponse`, `nodes_invite`, `duq node --invite --android`, and the Mini App `AddNodeScreen`. Also fix `nodeActionsAdapter.Invite` in `cmd/duq/node_install.go` so `WindowsInstallCommand` is no longer dropped.
- **Android revision handling:** Exclude `android-*` node versions from desktop binary `Upgradable` status and server-pushed desktop `Upgrade` auto-upgrade attempts, because Android nodes update via signed APK releases in `duq-ecosystem/duq-android`.

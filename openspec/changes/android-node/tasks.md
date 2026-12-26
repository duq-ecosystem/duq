# Tasks: android-node

## Implementation

- [ ] Add `pkg/nodemobile` (`nodemobile.go`, `files.go`, `nodemobile_test.go`) and update `.golangci.yaml` (`depguard`) and `AGENTS.md`.
- [ ] Add `android_install_url` and `android_pair_url` to `proto/duq/client/v1/client.proto`, regenerate protobuf bindings, and update `internal/nodes`, `internal/nodes/manager`, `internal/nodes/link`, `internal/programs`, `internal/client`, `cmd/duq`, and `web/src`.
- [ ] Fix `nodeActionsAdapter.Invite` in `cmd/duq/node_install.go` to forward `WindowsInstallCommand` alongside Android fields.
- [ ] Add unit tests across Go (`pkg/nodemobile`, `internal/nodes/manager`, `internal/nodes/link`, `internal/client`, `cmd/duq`, `test/specs`) and Mini App (`web/src/App.test.tsx`).
- [ ] Create `duq-ecosystem/duq-android` with `go-bridge/` (`gomobile`), native Kotlin app (`ai.duq.node`), Concentus Opus audio bridge, foreground service, APK updater, unit tests, and separate `.github/workflows/ci.yaml`.

## Production verification

- [ ] Verify `duq-ecosystem/duq-android` CI builds, tests, signs, and publishes `duq-node.apk` to `edge` release (`apksigner verify` + SHA-256).
- [ ] Verify `GET /node-install/{token}/android`, `POST /node-install/{token}/claim`, and live `nodemobile` session against production `159.195.210.233:9090` (`GET /nodes/<name>` returns 200, voice enabled, no desktop auto-upgrade attempt).
- [ ] Verify permanent desktop nodes `pc` and `laptop` stay online at the latest `master` revision.

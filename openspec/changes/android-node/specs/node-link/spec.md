# node-link Delta

## ADDED Requirements

### Requirement: Exported mobile node bridge package
`pkg/nodemobile` SHALL expose `ClientCredentials`, `ParseInvite`, `Claim`, `NewFiles`, `Start`, and `Session` (`Stop`, `Wait`, `TriggerListen`, `StopListen`, `SetMuted`, `ToggleMute`, `Muted`) over `internal/node`, `internal/node/host`, `internal/nodes`, and `internal/tunnel/tls` without opening network listeners, connections, or default HTTP transports, and SHALL be governed by a strict `depguard` rule in `.golangci.yaml`.

#### Scenario: Pipeline: Mobile bridge parses invites, claims credentials, and runs a voice and file session
- **GIVEN** an in-memory `link.Link` with `nodestest`/`secretstest`, a stub claim HTTP handler, and a fake `AudioBridge`
- **WHEN** `ParseInvite`, `Claim`, `NewFiles`, and `Start` run with `TriggerListen`, `SetMuted`, `ToggleMute`, `FlushPlayback`, and file read/write
- **THEN** the mobile session connects with an `android-` revision, streams voice and HUD updates, rejects path traversal outside `FilesRoot`, and exits cleanly on `Stop`

### Requirement: Android invite landing page, deep-link pairing, and APK version isolation
`duq` SHALL include `android_install_url` (`GET /node-install/{token}/android`) and `android_pair_url` (`duq://pair?origin=...&token=...`) in node invites (`nodes.InviteOffer`, `nodes_invite`, `CreateNodeInviteResponse`, and `duq node --invite --android`). `GET /node-install/{token}/android` SHALL render a dark-themed onboarding page without consuming the invite token. Nodes reporting an `android-` version prefix SHALL NOT be marked `Upgradable` or targeted by desktop binary auto-upgrade.

#### Scenario: Pipeline: Android invite page does not consume token and android-prefixed nodes skip binary auto-upgrade
- **GIVEN** an unexpired node invite and a connected node reporting version `"android-rev1"`
- **WHEN** `GET /node-install/{token}/android` is requested twice, `duq node --invite --android` runs, and `link.Link` accepts `"android-rev1"` while `Manager.List` runs
- **THEN** both `GET`s return 200 HTML with the APK download URL and `duq://pair` link, `Manager.List` reports `Upgradable: false`, and `Link` skips binary `Upgrade`

# Design: node-auto-upgrade

## Event-driven upgrade on tunnel acceptance (`A-18`)
- `link.WithAutoUpgrade()` enables automatic upgrades on `Link` (configured in `cmd/duq/core.go`).
- In `Link.accept(ch)`, after `Accepted` succeeds and `Info` is fetched (when `l.store != nil || l.autoUpgrade`), `maybeAutoUpgrade(ch, name, version)` checks:
  - `l.autoUpgrade` is enabled, a binary source is configured, and `l.revision != ""` and `nodeVersion != ""`;
  - if `nodeVersion == l.revision`, reset any recorded auto-upgrade failure count for `name`;
  - if `nodeVersion != l.revision`, guard per-node concurrency (`upgradeInFlight[name]`) and bounded retries (`maxAutoUpgradeAttempts = 2` in `autoAttempts[name]`), then run `Upgrade` asynchronously on `ch.Context()` with a 2-minute timeout.
- On permanent errors (`codes.NotFound`, `codes.Unimplemented`, or `"not available"` / `"is not signed"` / `"not configured"`), stop retrying for the current revision and leave the tunnel open.
- On success, close `ch` and cancel active audio streams for `name` so the host supervisor (`systemd` or `duq-node --supervise`) immediately restarts on the newly signed binary.

## Windows Job Object cleanup per supervised run
- `internal/node/host/unit_windows.go` creates and closes a `JOB_OBJECT_LIMIT_KILL_ON_CLOSE` Job Object per child iteration inside `runSupervisedChild`, ensuring child `msedge.exe` HUD processes exit cleanly before the upgraded binary starts.

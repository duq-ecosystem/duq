# Tasks: node-auto-upgrade

- [ ] Add `link.WithAutoUpgrade()` and bounded event-driven upgrade in `internal/nodes/link`
- [ ] Enable `link.WithAutoUpgrade()` in `cmd/duq/core.go`
- [ ] Scope Windows supervisor `KillOnClose` Job Object per child iteration in `internal/node/host/unit_windows.go`
- [ ] Cover auto-upgrade success, retry limits, permanent errors, and state resets with unit tests
- [ ] Verify CI, prod deployment, and live automatic self-upgrades on both `pc` (Windows 11) and `laptop` (Ubuntu)

# Design: windows-node

## Multi-target binary layout and signing
- Native image binary: `/usr/local/bin/duq-node` (and `.sig`)
- Cross-compiled Linux ARM64: `/usr/local/bin/duq-node-linux-arm64` (and `.sig`)
- Cross-compiled Windows AMD64 (`-H=windowsgui`): `/usr/local/bin/duq-node-windows-amd64.exe` (and `.sig`)
- Every variant is signed with `RELEASE_KEY` over `release.Statement("duq-node", revision, bytes)` so `release.Verify(..., release.Node, ...)` verifies all platforms uniformly.

## Windows lifecycle without `systemd`
- `duq-node install --env-file <path>` registers `\Duq\duq-node` in Windows Task Scheduler with `LogonTrigger` (`InteractiveToken`, `LeastPrivilege`), running `duq-node.exe --supervise --env-file "<path>"`, and immediately starts the task.
- `--supervise` runs a Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) supervising child `duq-node.exe --env-file "<path>"` in `superviseLoop` (250 ms restart on clean upgrade exit, 2 s on error).
- `ReplaceExecutable` stages `<exe>.new`, renames `<exe>` to `<exe>.old`, renames `<exe>.new` to `<exe>`, and cleans up `<exe>.old` on the next startup.

## Coverage & testability on Linux CI
- Task Scheduler XML generation, installation/uninstallation orchestration, supervisor loop, `.old` executable replacement, tray BGRA icon rendering, and PowerShell invite script generation live in OS-independent Go files and are unit-tested on Linux.
- `*_windows.go` files hold only minimal Win32/kernel32 bindings.

# Change: windows-node

## Why

Duq already compiles `duq-node` for Windows, but server-side packaging, invite delivery, signed binary updates, service supervision, self-replacement, and the Windows system tray are still Linux-only. Supporting Windows 11 PCs (plus `linux/arm64` binary distribution) lets the owner install, run, view HUD history/status, and remotely upgrade `duq-node` on a Windows workstation with one PowerShell command.

## What Changes

- **Multi-target node builds and signing:** Build and sign `duq-node-linux-arm64` and `duq-node-windows-amd64.exe` alongside the native `duq-node` binary in `Dockerfile` and `.github/workflows/ci.yaml`.
- **Multi-target node distribution and updates:**
  - Extend `NodeUpdateService.DownloadBinary` (`DownloadBinaryRequest{os, arch}`) and `/node-install/{token}/duq-node?os=&arch=` to serve the requested OS/architecture binary and signature (defaulting to the server's OS/arch when omitted).
  - Add `WindowsInstallCommand` (`irm .../node-install/{token}/install.ps1 | iex`) to `nodes.InviteOffer`, `ClientService.CreateNodeInviteResponse`, `nodes_invite`, `duq node --invite --windows`, and Mini App `AddNodeScreen`.
- **Windows node lifecycle & tray:**
  - Support `--env-file` (with UTF-8 BOM stripping) and `--supervise` in `cmd/duq-node`, and pass the real `cfg.Key.Text()` (not masked `cfg.Key.String()`) to `HudConfig`.
  - Implement atomic `.old` executable replacement in `internal/node/host` so running Windows `.exe` binaries can self-upgrade, plus Windows Task Scheduler XML registration (`\Duq\duq-node`), Job-Object-backed child supervision, and native Win32 system tray (`Shell_NotifyIconW`) with dynamic BGRA status icon.

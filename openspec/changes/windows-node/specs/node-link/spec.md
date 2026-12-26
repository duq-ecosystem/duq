## ADDED Requirements

### Requirement: Multi-target node binary distribution and signed updates
`duq` SHALL build, sign (with `program duq-node`), and serve `duq-node` binaries for `linux/amd64`, `linux/arm64`, and `windows/amd64` over `GET /node-install/{token}/duq-node?os=<os>&arch=<arch>` and `NodeUpdateService.DownloadBinary(DownloadBinaryRequest{os, arch})`, defaulting empty OS/arch to the server's platform and returning not-found for unsupported targets.

#### Scenario: Pipeline: Core serves target node binary and signature for Windows and Linux
- **GIVEN** a `link.Link` configured with multi-target binary readers and a valid node key
- **WHEN** `node.DownloadAndVerifyTarget` requests `("windows", "amd64")` and then an unsupported target `("plan9", "amd64")`
- **THEN** the Windows binary verifies against `release.Node` and the unsupported target returns `NotFound`

### Requirement: Windows PowerShell invite, scheduled task lifecycle, and tray HUD
`duq` SHALL serve a PowerShell installer at `GET /node-install/{token}/install.ps1` and include `windows_install_command` in node invites. `duq-node` SHALL accept `--env-file` (stripping UTF-8 BOM) and `--supervise`, pass `cfg.Key.Text()` to `HudServer`, replace running executables via `.old` rename, manage `\Duq\duq-node` Task Scheduler lifecycle, and render a Windows system tray icon when an interactive desktop session is active.

#### Scenario: Pipeline: Windows invite script, Task Scheduler XML, supervisor loop, and .old replacement work across platforms
- **GIVEN** an unexpired node invite, a temporary executable and `.env` file, and a stubbed command runner
- **WHEN** `WindowsScript` renders `install.ps1`, `installWindowsTask` registers `\Duq\duq-node`, `superviseLoop` restarts after a clean upgrade exit, and `ReplaceExecutable` replaces an existing binary
- **THEN** `install.ps1` targets `os=windows&arch=amd64`, the Task Scheduler XML launches `--supervise --env-file` in `InteractiveToken` mode, `superviseLoop` restarts until `ctx` is canceled, and `ReplaceExecutable` atomically swaps the binary via `.old`

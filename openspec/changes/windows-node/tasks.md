# Tasks: windows-node

- [x] Extend `proto/duq/node/v1/node.proto` and `proto/duq/client/v1/client.proto` and regenerate Go/TS code
- [x] Build and sign `duq-node-linux-arm64` and `duq-node-windows-amd64.exe` in `Dockerfile` and `.github/workflows/ci.yaml`
- [x] Serve multi-target binaries and `install.ps1` in `internal/nodes/manager`, `internal/nodes/link`, `internal/node`, `internal/client`, and `cmd/duq`
- [x] Expose Windows PowerShell invite command in `AddNodeScreen` (`web/src/NodesScreens.tsx`) and cover with Vitest tests
- [x] Implement Windows Task Scheduler lifecycle, `--env-file`/`--supervise`, `.old` binary replacement, `NodeKey` fix, and Win32 tray in `cmd/duq-node` and `internal/node/host`
- [x] Verify unit tests, linter, cross-compilation (`windows/amd64`, `linux/arm64`), Mini App build, CI, prod deployment, and live Windows 11 PC

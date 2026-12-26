## Tasks

- [x] Validate OpenSpec change `hud-chat-ui` with `openspec validate --all --strict`
- [x] Extend `proto/duq/client/v1/client.proto` (`ListActivityRequest.conversation_only`, `ActivityItem.channel`, `ActivityItem.modality`) and regenerate Go/TS bindings
- [x] Extend `internal/agent.SummarizeTurn`, `internal/client.StatusReader.Activity`, and `cmd/duq.clientStatus.Activity` with `conversationOnly` filtering, channel/title resolution, and `clientSummaryCut = 1200` + unit tests
- [x] Update `internal/node/host` (`/history` `conversationOnly: true`, idle text cleanup, `drag_start`/`drag_move`) and `desktop_linux.go` / `hud_windows.go` (English tray/tooltips, draggable `380x58` / `380x460` placement, monochrome tray SVGs) + unit & integration tests
- [x] Replace Russian placeholders in `web/src/NodesScreens.tsx` and `internal/nodes/manager/tools.go`
- [x] Redesign `internal/node/host/ui/*` into Precision Industrial Dark English chronological chat with monochrome SVG icons and zero outer shadow clipping
- [x] Run full local checks (`openspec validate`, `buf`, `golangci-lint`, `go test -race`, Windows cross-compile, `npm --prefix web test`) and deploy/verify on `DISPLAY=:0`

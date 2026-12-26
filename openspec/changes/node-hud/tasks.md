# Tasks: node-hud

- [x] 1. Update `proto/duq/voice/v1/voice.proto` and `proto/duq/client/v1/client.proto` (`HudPhase`, `HudState`, `NodeStatus.id`/`description`, `CreateNodeInvite*`/`RenameNodeRequest.description`) and regenerate Go, TS, and Python protobufs
- [x] 2. Add `0018_nodes_identity.sql`, `nodes.NewID`/`ParseID`, `nodes.Store.SetMeta`, Postgres persistence, and `nodes/manager` UUID + description + `DUQ_CLIENT_ORIGIN`/`DUQ_NODE_ID` claim/script support via TDD
- [x] 3. Add `agent.Parts.NodeLabel` and wire node `title` + `description` enrichment in `cmd/duq/core.go` via TDD
- [x] 4. Extend `internal/client`, `cmd/duq` `launchValidator` (`Authorization: node <id-or-name>:<key>`), and Mini App (`web/`) for node UUID + description via TDD
- [x] 5. Implement `AudioDown.hud` telemetry in `voice/src/duq_voice/` (`session.py`, `grpc_server.py`) and `internal/voice/brain` via TDD
- [x] 6. Implement PCM RMS metering, `VoiceController` (`ToggleMute`, `TriggerListen`, `StopListen`), and `OnHud` in `internal/node` via TDD
- [x] 7. Implement cross-platform HUD (`internal/node/host` loopback HTTP+SSE server, `ClientService.ListActivity` proxy, embedded animated Duck UI, Windows tray/overlay; `internal/node/voice` Linux `dlopen` GTK3+WebKit2GTK+AppIndicator, headless fallback) and wire in `cmd/duq-node` via TDD
- [x] 8. Run `openspec validate --all --strict`, `buf lint`/`breaking`, `golangci-lint`, `govulncheck`, `gitleaks`, Go/TS/Python test suites, and Windows cross-compile check

## Production verification

- [ ] 9. Verify migration `0018`, paired node UUID + description, `ClientService` node-key auth, and upgraded `duq-node` Duck HUD + tray live on production and Denis's laptop (`DISPLAY=:0`)

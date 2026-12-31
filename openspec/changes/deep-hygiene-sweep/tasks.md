## 1. Implementation

- [x] 1.1 Export `channel.SayChoicePrefix`, delete duplicate `channeltest.RichContract`, remove `groupMeta.adminKnown` and `Channel.command`, deduplicate `userDisplayName`, and refresh Telegram address comments
- [x] 1.2 Add `toolschema.Decode` with unit tests, replace duplicate `decodeChecked` in `internal/skills/tools` and `internal/triggers/runner`, and remove unused `skillstest.NewWithClock`
- [x] 1.3 Clean up `internal/agent` (`isOwnerSession` `"task:"` prefix, `approvalOrigin` unused return, `talkerTurns` / `turn.talkerMsgs` trigger staging, `send_file` description, `channel.SayChoicePrefix`)
- [x] 1.4 Remove unused `connectors.Resources.Unsubscribe` port method and test-only `manager.Featured` wrapper across `internal/connectors/*` and `internal/client/client_test.go`
- [x] 1.5 Remove dead hash aliases and duplicate `formatActivityInput` in `web/src/App.tsx`, and sync `AGENTS.md` and `docs/architecture.md`

## Production verification

- [ ] Verify the deployed `duq` core starts cleanly and passes healthcheck on production

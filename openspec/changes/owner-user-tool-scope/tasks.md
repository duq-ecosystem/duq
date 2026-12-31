## 1. Channel MessageDeleter Port & Telegram Adapter

- [x] 1.1 Add 1-method `channel.MessageDeleter` (`Delete(ctx, address, messageID)`) in `internal/channel/rich.go`, implement `DeleteMessage` in `internal/channel/telegram/rich.go`, and add recording + contract coverage in `internal/channel/channeltest`.
- [x] 1.2 Add `action: "delete"` to `chat_action` (`internal/agent/rich.go`) permitted solely on owner-initiated turns and rejected on non-owner turns, with unit tests in `internal/agent/rich_test.go`.

## 2. User-Scoped Tool Gating Across Sessions

- [x] 2.1 Gate `turnTools` and `withRichTarget` in `internal/agent` by turn author (`isOwnerTurn`: `isOwnerSession`, `ByOwner`, `kindTrigger`, `kindApproval`) rather than session, exposing full `Gate` tools (plus `configure_this_chat` in group sessions) on owner turns and physically stripping non-owner turns to local non-delete `ChatTools`.
- [x] 2.2 Remove redundant `ExternalGate` wiring from `internal/agent` and `cmd/duq`, and update unit/integration tests and `AGENTS.md`.

## Production verification

- [ ] 3.1 Deploy to production (`CI/CD <= 3m`) and verify live in Telegram `🦆 Duq & friends` (`4:20` topic with a topic `prompt` referencing a skill: owner drops raw strain notes, Duq reads the skill, fetches strain facts, saves to Obsidian, deletes the raw message, and posts the formatted card; non-owner remains quarantined).

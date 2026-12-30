## 1. Telegram Admin Detection & Core Policy Sync

- [x] 1.1 Add `IsAdmin` to `channel.MembershipChange` and `BotAdmin` to `channel.Inbound`; emit `my_chat_member` admin promotion/demotion transitions and cache `GetChatMember` bot admin status in `internal/channel/telegram`.
- [x] 1.2 Default newly admitted owner groups to `require_mention = !botIsAdmin` and sync `require_mention` on `my_chat_member` admin promotion/demotion in `internal/agent/intake.go`.

## 2. In-Group Owner Configuration & Shared-Chat Discretion

- [x] 2.1 Offer room-scoped `configure_this_chat` (`require_mention`, `prompt`) solely on `ByOwner == true` group turns in `internal/agent/turns.go` and `internal/agent/chats.go`, keeping non-owner turns strictly limited to `chatTools`.
- [x] 2.2 Record `Addressed` on `inputData`, omit pre-reply `"typing"` on unaddressed group turns, emit `[unaddressed]` in `nonMainMessageSeen`, and add shared-room discretion & `[unaddressed]` `NO_REPLY` rules in `internal/persona/agent.md` within `MaxAgentBytes`.
- [x] 2.3 Add TDD pipeline tests across `internal/channel/telegram`, `internal/agent`, and `internal/persona`, and run `openspec validate --all --strict`, `go test -race`, and `golangci-lint run ./...`.

## Production verification

- [ ] 3.1 Deploy to production, verify `🦆 Duq & friends` (`-1004345679439`) syncs `require_mention = false` as an admin bot, and verify natural non-leaking group behavior on live Telegram turns.

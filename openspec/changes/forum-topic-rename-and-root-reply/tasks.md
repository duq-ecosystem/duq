## 1. Telegram Topic Rename & Root-Reply Fixes

- [x] 1.1 Use `ensureTopicNameIfEmpty` in `recordReplyTopic` and ignore `ReplyToMessage.ForumTopicCreated != nil` in `extractReplyInfo` in `internal/channel/telegram`.
- [x] 1.2 Add optional `title` to `configure_this_chat` and preserve non-empty stored `chat_policies.title` across regular user messages in `internal/agent/intake.go` and `internal/agent/chats.go`.
- [x] 1.3 Add TDD tests in `internal/channel/telegram/group_test.go` and `internal/agent/group_test.go`, and run `openspec validate --all --strict`, `go test -race`, and `golangci-lint run`.

## Production verification

- [ ] 2.1 Deploy to production, sync renamed topic titles (`4:20`, `crypto digest`) in `🦆 Duq & friends`, and verify top-level forum topic messages preserve renamed titles with zero bogus `reply` metadata.

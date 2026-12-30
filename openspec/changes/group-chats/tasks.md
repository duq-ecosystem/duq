# Tasks: group-chats

## Implementation

- [x] Partition `state` in `internal/agent/events.go`, `ledger.go`, `context.go`, and `joining.go` into `threads map[string]*thread` keyed by `inputData.Session` (default `"main"`), restrict `TalkerMessages` to `"main"`, and add optional `session` filtering to `journal` lookback (`lookback.go`)
- [x] Add migration `0023_chat_allowlist.sql` (`chat_policies`), declare 4-method `identity.Allowlist` in `internal/identity`, and implement it in `internal/identity/postgres` and `internal/identity/identitytest` with contract tests in `test/integration`
- [x] Extend `internal/channel` (`GroupLeaver`, group/topic `Inbound` fields `ChatKind`, `ChatTitle`, `SenderName`, `Addressed`, `Membership`) and `internal/channel/telegram` (`my_chat_member` updates, `LeaveChat`, `group`/`supergroup` and `<chat_id>/topic/<thread_id>` `MessageThreadID` routing, bot `@mention`/reply detection)
- [x] Implement zero-token group join guard (`AddedBy == owner` allowlists, otherwise `LeaveChat`) and zero-token stranger DM `Allow / Block` choice card gate in `internal/agent/intake.go`, plus bounded passive room message window and `manage_chats` owner tool (`internal/agent/chats.go`)
- [x] Enforce hard `non-main` capability quarantine in `internal/agent/turns.go` (omitting all host/connector/admin tools outside `"main"`, framing non-owner messages via `said.Theirs`, suppressing `Drafts` in `"group:*"` in favor of `SendAction("typing")` and reply-targeted answers) and verify all unit, spec, integration, and linter checks

## Production verification

- [ ] Deploy to production and verify on live Telegram: `my_chat_member` auto-allowlist when added by owner vs instant `leaveChat` when added by another account, forum topic routing, passive room context with `require_mention` + group `prompt`, 0-token stranger DM `Allow / Block` card, and zero `"main"` context or host-tool leakage in group/non-owner chats (`A-13`)

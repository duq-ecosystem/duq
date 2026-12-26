## 1. Port and formatter (`internal/channel`)

- [x] 1.1 Add `Progress`, `ProgressHandle`, `ProgressReporter`, `FormatProgress`, `FormatProgressDone`, and `FormatProgressFail` in `internal/channel/progress.go` with unit tests in `internal/channel/progress_test.go`

## 2. Test double and contract (`internal/channel/channeltest`)

- [x] 2.1 Implement `ProgressReporter` / `ProgressHandle` on `channeltest.Channel` (`Progress()` view, pinned/text inspection, duplicate skipping) and add the optional `ProgressReporter` scenario to `channeltest.Contract` and `channeltest_test.go`

## 3. Telegram implementation (`internal/channel/telegram`)

- [x] 3.1 Implement `channel.ProgressReporter` in `internal/channel/telegram/progress.go` (`sendRichMessage` silent, best-effort `pinChatMessage`/`unpinChatMessage`, throttled `editMessageText` with dedupe and 429 `retry_after`, unthrottled `Done`/`Fail`) and add `testing/synctest` tests in `internal/channel/telegram/progress_test.go`

## Production verification

- [ ] Verify PR CI finishes under three minutes with all checks, `mutation-diff`, and SonarQube Cloud Quality Gate green (>= 80% new coverage), merges to `master`, deploys to production, and archive `channel-progress`

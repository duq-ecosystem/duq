## Why

Long-running background operations such as multi-gigabyte `node_transfer` file streams need live, non-spamming feedback in chat channels. Without a dedicated progress reporting port, callers would either post a flood of separate messages or bypass the `channel` port to call platform edit and pin APIs directly.

## What Changes

- Add optional port interfaces `ProgressReporter` and `ProgressHandle` plus value struct `Progress` to `internal/channel/progress.go` (stdlib-only, `A-2`/`A-3`/`A-4`, identifying targets by `address string` like every other `channel` interface).
- Add pure cross-channel formatters `FormatProgress`, `FormatProgressDone`, and `FormatProgressFail` in `internal/channel/progress.go` producing a compact bar, percentage, IEC byte counters, throughput, and ETA (or indeterminate status when total is unknown).
- Add in-memory `ProgressReporter` / `ProgressHandle` support (`Progress()` view and inspection helpers) and contract scenarios to `internal/channel/channeltest`.
- Implement `channel.ProgressReporter` in `internal/channel/telegram/progress.go`:
  - `StartProgress` sends one silent `sendRichMessage` and best-effort pins it via `pinChatMessage` (`disable_notification: true`).
  - `Update` edits the same message via `editMessageText` (`rich_message`), throttling edits to at most once every 2.5 seconds, skipping duplicate rendered text, and honoring Telegram 429 `retry_after` waits.
  - `Done` and `Fail` bypass throttling to perform the final `editMessageText`, then best-effort unpin the message via `unpinChatMessage`.
- Stored state: none (zero tables, zero migrations, zero secrets, zero new `.env` variables). Deliberately absent: wiring `ProgressReporter` into `node_transfer` (tracked separately) and retry loops inside `Update`.

## Capabilities

### New Capabilities
- `channel-progress`: Optional `channel.ProgressReporter` port, pure progress bar formatting helpers, `channeltest` memory double and contract cases, and Telegram pinned/throttled implementation.

### Modified Capabilities
None.

## Impact

- `internal/channel/progress.go`, `internal/channel/progress_test.go`
- `internal/channel/channeltest/channel.go`, `internal/channel/channeltest/contract.go`, `internal/channel/channeltest/channeltest_test.go`
- `internal/channel/telegram/progress.go`, `internal/channel/telegram/progress_test.go`
- Zero changes to `.golangci.yaml`, `deploy/`, `proto/`, `cmd/`, or `internal/agent`.

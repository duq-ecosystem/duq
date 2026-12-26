# channel-progress Specification

## Purpose

Defines the optional `channel.ProgressReporter` port for long-running background operations, pure cross-channel progress formatting helpers, `channeltest` double and contract scenarios, and the Telegram implementation using one silently pinned, throttled editable message that unpins when finished or failed.

## Requirements

### Requirement: Optional ProgressReporter port and progress formatting
`internal/channel` SHALL declare `Progress`, `ProgressHandle` (`Update`, `Done`, `Fail`), and `ProgressReporter` (`StartProgress`), remaining stdlib-only (`A-2`, `A-3`, `A-4`). It SHALL provide `FormatProgress`, `FormatProgressDone`, and `FormatProgressFail` to render bar, percentage, IEC bytes, throughput, and ETA, or indeterminate status when `Total <= 0`.

#### Scenario: Pipeline: FormatProgress renders bar percentage units rate and ETA
- **GIVEN** a `Progress` measurement with `Current`, `Total > 0`, `RateBytesPerSec > 0`, `ETA > 0`, and optional `Detail`
- **WHEN** `channel.FormatProgress` formats it with a title
- **THEN** the output contains the title, a 10-cell `[█░]` bar, rounded percentage, shared-unit IEC byte pair, rate, ETA, and detail

#### Scenario: Pipeline: FormatProgress handles unknown total completion and failure
- **GIVEN** measurements with `Total <= 0`, zero values, over-total `Current`, and completion/failure strings
- **WHEN** `FormatProgress`, `FormatProgressDone`, and `FormatProgressFail` format them
- **THEN** unknown totals omit the bar and percentage, empty indeterminate state renders `In progress…`, over-total clamps to 100%, and `Done`/`Fail` prefix `✓`/`✗` with sensible fallbacks

### Requirement: In-memory double and contract suite for ProgressReporter
`internal/channel/channeltest` SHALL implement `channel.ProgressReporter` and `channel.ProgressHandle` via a `Progress()` view on `channeltest.Channel`, tracking posted count, pinned state, rendered text, and duplicate-skipping. `channeltest.Contract` SHALL run a `ProgressReporter` scenario only on channels implementing `channel.ProgressReporter`, verifying that starting, updating, and completing or failing progress posts only one message per handle.

#### Scenario: Pipeline: Channel progress contract runs on channels implementing ProgressReporter
- **WHEN** `channeltest.Contract` runs on `channeltest.Channel.Progress()` and on `telegram.Channel`
- **THEN** `ProgressReporter` runs only on channels offering it, starts one posted message per operation, updates and finishes it without posting extra messages, and passes every assertion

### Requirement: Telegram ProgressReporter pins edits throttles and unpins safely
`internal/channel/telegram` SHALL implement `channel.ProgressReporter`: `StartProgress` validates `address`, sends one silent `sendRichMessage`, and best-effort pins it silently. `Update` edits via `editMessageText` (`rich_message`) throttled to 2.5 seconds, skipping duplicates and honoring 429 `retry_after`. `Done` and `Fail` bypass throttling, edit, and best-effort unpin idempotently.

#### Scenario: Pipeline: Telegram starts pins updates with throttling and finishes progress with unpin
- **GIVEN** a Telegram channel backed by a recording HTTP transport inside a `testing/synctest` bubble
- **WHEN** `StartProgress` is called, followed by immediate `Update`, an `Update` after 3 seconds, and `Done` (and another operation ending in `Fail`)
- **THEN** Telegram receives one silent `sendRichMessage`, one silent `pinChatMessage`, no edit for the immediate update, one `editMessageText` after 3 seconds, one final `editMessageText` bypassing throttling, and one `unpinChatMessage`

#### Scenario: Pipeline: Telegram skips duplicate progress text and respects 429 retry_after
- **GIVEN** an active Telegram progress handle
- **WHEN** `Update` renders identical text after the throttle window, or receives HTTP 429 with `retry_after: 10`
- **THEN** duplicate text triggers no `editMessageText`, and subsequent `Update` calls within 10 seconds are skipped while `Done` still sends the final edit and unpins

#### Scenario: Pipeline: Telegram ignores pin and unpin failures and rejects invalid chat addresses
- **GIVEN** a Telegram transport that rejects `pinChatMessage` or `unpinChatMessage` with HTTP 400
- **WHEN** `StartProgress` runs with an invalid address `"abc"`, or starts and finishes against a chat where pinning or unpinning fails
- **THEN** `"abc"` fails with `channel.ErrRefused` and zero HTTP calls, failed `pinChatMessage` does not fail `StartProgress` and skips `unpinChatMessage`, and failed `unpinChatMessage` does not fail `Done` or `Fail`

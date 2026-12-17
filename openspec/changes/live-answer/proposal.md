## Why

The owner sends a message and sees nothing until the whole answer arrives, sometimes a minute later. The owner decided
that the live answer is part of the current version `0.0.0.0` and is done now: the answer appears in Telegram as it is
written, with Telegram's own drafts for AI bots, and the real text of the model's thinking is shown in Telegram's
thinking block above the answer for the whole turn, on every engine (revised by the owner on 17.12.2026: the thought
stays above the growing answer, and it is the latest paragraph in full). Every engine runtime already writes the answer and the thinking
in pieces, or does when asked.

## What Changes

- **The engine port reports the message as it is written.** `engine.Request` gets `Watch func(dialog.Message)`. Every
  adapter calls it, in order, with the model's message as it stands each time its runtime reports progress: a reasoning
  part with the reasoning so far, once the model has started to think, and a text part with the text so far as the
  call's reply would hold it if the call ended there. A call without a watcher reports nothing.
  - `claude`: the CLI runs with `--include-partial-messages --thinking-display summarized`, the flag the official Agent
    SDK passes for its option `thinking.display`; the adapter reads the `stream_event` lines and the `system` lines of
    subtype `thinking_tokens`.
  - `native`: the call is made with `stream: true` and `stream_options.include_usage: true`; the adapter reads the
    server-sent events, `delta.reasoning_content` and `delta.content`.
  - `antigravity`: the `agent_thought_chunk` and `agent_message_chunk` updates the adapter already receives are
    reported as they arrive.
- **The channel port gets drafts.** `internal/channel` gets the interface `Drafts`, the value `Draft` (the answer so far
  as Markdown and the thinking so far) and the error `ErrDraftLater`. The engine and the
  agent do not learn which platform shows it.
- **The agent drafts every turn in a channel that has drafts.** From the start of a turn until its outcome is sent, a
  drafter shows the turn's draft. It is driven only by events: the start of the turn and each report of the engine. One
  draft call is on its way at a time; a report that arrives meanwhile is shown by the next call, with the latest state.
  No timer, interval or keep-alive of Duq's own. The beginning of an answer that may still be the silence marker
  `NO_REPLY` is held back as thinking (OpenClaw's rule). A draft call that fails fails the turn.
- **The Telegram channel draws drafts.** One `sendRichMessageDraft` whose blocks are an `InputRichBlockThinking` with
  the latest paragraph of the thinking in full, once the thinking has words, followed by the answer so far: the text and
  entities of the very functions that make the final message, its first message when the answer is longer than one,
  each entity turned into its rich form. Nothing to show yet: `sendMessageDraft` with an empty text, Telegram's
  "Thinking…" placeholder. One draft identifier per turn. The adapter keeps Telegram's published
  limit of drafts per chat (20 calls in 5 seconds, 40 in 30 seconds) and the `retry_after` of a `429`: a draft the
  limit does not allow now is not sent, and the next report tries again.
- **The final message takes the draft's place.** Every message Telegram receives from Duq is a rich message
  (`sendRichMessage`) of the same blocks as the draft's answer: the Bot API names `sendRichMessage` as the call that
  persists a rich draft, and production showed a `sendMessage` after a rich draft leaving the draft on the screen with
  the answer twice. A long answer is split at the rich message's limit of 32768 characters, not at 4096.
- **Configuration.** `DUQ_TELEGRAM_DRAFTS_SHORT` (20),
  `DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS` (5), `DUQ_TELEGRAM_DRAFTS_LONG` (40) and `DUQ_TELEGRAM_DRAFTS_LONG_SECONDS` (30)
  are added to `deploy/.env.example` and `deploy/compose.yaml`; the core refuses to start without them.

## What is stored

Nothing new. A draft is a picture of a turn in progress, not a fact of the conversation: the journal (`A-6`) keeps, as
today, `model.replied` with the whole message once the model has finished, and nothing of a half-written answer. A
draft's identifier is the `seq` of the turn's `input.received`, so it needs no state of its own. The record of the
latest draft calls per chat, which the limit needs, lives only while the core runs: a restart loses nothing a later
draft needs, since Telegram's own `429` covers calls made before it. Nothing crosses a process boundary, so there is no
bus message (`A-5`, `A-16`).

## Deliberately absent

- A stream in a group chat: Telegram's drafts take a private chat only, and the core answers in private chats only.
- A timer, an interval, a keep-alive or a minimum size of Duq's own between drafts. A draft that gets no new report for
  30 seconds, during a compaction for instance, disappears until the next report, as Telegram's drafts do.
- A sleep on a `429` or on the limit: a draft that may not go now is skipped; the next report or the final message
  supersedes it.
- A retry of a failed draft call, a fall back to editing a message, or an answer delivered without its draft after a
  draft failed.
- Sending a full message of a long answer before the turn has finished: the final messages are sent at the end, as
  today, so that a turn that fails leaves nothing of its answer in the chat.
- The stop button of a draft (`can_stop`): stopping a turn is the capability `stop-and-steer`.
- A typing indicator (`sendChatAction`): the draft shows from the start of the turn, and the indicator would spend the
  same per-chat limit.
- A length of the thought of Duq's own: the paragraph is cut only at Telegram's limit of a rich message.
- A second Markdown parser for the draft, or Telegram's `markdown` field: the draft's rich blocks are made from the
  final message's text and entities.
- The thinking of the summarising call of a compaction: that call has no watcher.
- Any change of what the journal, the inbox or the bus hold.

## Capabilities

### New Capabilities

- `live-answer`: the owner sees the answer in the private chat as it is written, the model's thinking in Telegram's
  thinking block before it; every engine adapter reports a call's message as it is written.

### Modified Capabilities

- `architecture`: a runtime that reports the failure of its model request in place of an answer fails the call with
  its own text of the failure (D-11). The verification on production found it: the Antigravity runtime writes a failed
  request as a message chunk, which the live answer showed, and the turn failed with `the engine reported no usage.`

- `telegram-text-turn`: the answer is sent with `sendRichMessage`, and a long answer is split at 32768 UTF-16 units
  (D-12).
- `formatted-answers`: every text reaches Telegram as the blocks of a rich message made from the same text and
  entities (D-12). Archived after `formatted-answers`, whose requirements these deltas modify.

Silence stays as `chosen-silence` states it; the journal stays as `architecture` states it.

## Impact

- Code: `internal/engine` (the watcher), `internal/engine/claude`, `internal/engine/native`,
  `internal/engine/antigravity`, `internal/channel` (drafts), `internal/channel/telegram`, `internal/agent`.
- Configuration: `deploy/.env.example`, `deploy/compose.yaml`, the environment of `test/e2e`.
- Dependencies: none new; `telego` v1.14.0, already in `go.mod`, has `SendMessageDraft`, `SendRichMessageDraft`,
  `SendRichMessage` and `InputRichBlockThinking`.

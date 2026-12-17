## Open questions for the owner

The owner's requirements settle that the answer streams in the private chat with the owner, that group chats need no
stream, and that the model's thinking is shown briefly and neatly. They do not settle the points below. The spec delta,
the design and the tasks are written on the recommended option of each; an answer other than the recommendation changes
the requirements the question names, and the change is revised before it is approved.

1. **What the thinking shows, and when it goes** (requirements "Thinking is shown in one short line", "The thinking
   gives way to the answer").
   - A. Only Telegram's own "Thinking…" block, with no words of the reasoning; the same on every engine.
   - B. Telegram's own thinking block holding one line: the latest non-empty line of the reasoning written so far, cut
     to `DUQ_TELEGRAM_THINKING_LENGTH` characters (120) with `…`; the block alone where the engine shows no reasoning.
     It goes when the first words of the answer arrive; the final message holds no thinking.
   - C. As B while thinking, and the whole reasoning kept in the final message as a collapsed block above the answer.
   - **Recommendation: B.** It is "brief and neat", it shows the owner what the model is doing, and the final message
     stays the answer alone. The number 120 is a limit the owner names.

2. **The form of the live message** (requirement "The live answer looks like the final message"). The Bot API pairs a
   draft with its final message: `sendMessageDraft` is finalised by `sendMessage`, `sendRichMessageDraft` by
   `sendRichMessage`, and only the rich draft has Telegram's thinking block with a line of text in it. The parallel
   change of the formatting of answers decides which of the two the final message is.
   - A. Rich: the final answer is sent with `sendRichMessage` (Telegram's Markdown, compatible with the GitHub Markdown
     the models write; up to 32 768 characters in one message), and the draft with `sendRichMessageDraft`.
   - B. Plain: the final answer stays `sendMessage` (4096 characters), the draft is `sendMessageDraft`; the thinking is
     Telegram's empty-text "Thinking…" placeholder, or an italic line above the text for question 1 B.
   - **Recommendation: A.** It gives the native thinking block, the formatting the model writes, and eight times the
     room of one message. It needs the formatting change to send rich messages; this change follows whatever it sends.

3. **A turn that fails halfway** (requirement "A failed turn replaces the live answer").
   - A. The draft disappears and `Turn failed: <cause>` is sent, as today; nothing of the half-written answer stays in
     the chat, exactly as nothing of it stays in the journal or in the model's context.
   - B. The half-written text is sent as a message, followed by `Turn failed: <cause>`.
   - **Recommendation: A.** The chat then says what the journal says; with B the owner keeps a text the model never
     finished and never sees again in its context.

4. **An answer longer than one message** (requirement "A long answer streams the message being written").
   - A. The draft shows the message being written: once the text passes the limit of one message, the draft shows only
     what the last message would hold; all messages are sent at the end.
   - B. The draft shows the first message only and stops growing at the limit; the rest appears at the end.
   - C. Each message is sent as soon as it is full and the draft goes on with the next; this needs a new journal event
     per sent message, so that a restart does not send them again.
   - **Recommendation: A.** It keeps one delivery at the end and nothing new in the journal; with question 2 A the limit
     is 32 768 characters, which few answers reach.

5. **Long thinking without new words** (requirement "A draft stays while the model thinks"). Telegram shows a draft as
   "a temporary 30-second preview". The Claude engine on Opus reports that the model thinks but no words of it (see
   design D-2), so after 30 seconds of thinking without a new event the draft vanishes and the chat shows nothing until
   the answer starts. Only a timer can keep it: there is no event to send it on.
   - A. The core sends the current draft again when no draft has been sent for `DUQ_TELEGRAM_DRAFT_REFRESH` seconds
     (20), until the final message; a timer, named here as the owner's decision.
   - B. No timer: the draft vanishes after 30 seconds of silence and reappears with the next words.
   - **Recommendation: A.** Without it the stream fails exactly where the owner waits longest. It is the only timer of
     the change.

6. **Telegram answers `429 Too Many Requests` to a draft** (requirement "Drafts follow Telegram's pace"). Telegram
   states no rate limit of drafts; the change sends the next draft only when the previous call has been answered, so
   their pace is Telegram's own.
   - A. The core waits the `retry_after` seconds Telegram names in that answer, then sends the latest draft.
   - B. The turn fails with Telegram's error.
   - **Recommendation: A.** The wait comes from the API's own answer, not from a number of Duq's.

7. **Any other failed draft call** (requirement "A failed draft fails the turn").
   - A. The turn fails with `Turn failed: the live answer could not be shown: <error>`; the core goes on with the next
     turn.
   - B. The core stops with the error, as it does for a final message it could not send; after the restart the turn
     fails with `the core restarted.`
   - **Recommendation: A.** The failure is shown to the owner in the chat at once and stops nothing else. A draft that
     fails silently while the answer goes on is a degraded mode, which the project forbids, so it is not offered.

## Why

The owner sends a message and sees nothing until the whole answer arrives, sometimes a minute later. The owner decided
that the live answer is part of the current version `0.0.0.0` and is done now: the answer appears in Telegram as it is
written, and the model's thinking is shown briefly and neatly. Telegram's Bot API has a method made for this, the
message draft, and every engine adapter already receives the answer in pieces from its runtime or can.

## What Changes

- **The engine port reports the message as it is written.** A call may carry a watcher of its progress; every adapter
  calls it, in order, with the model's message as it stands each time the runtime has written more of it: the reasoning
  so far, and the text so far as the call's reply would hold it if the call ended there. A call without a watcher, such
  as the summarising call of a compaction, reports nothing. The reply of the call stays what it is today.
  - `claude`: the CLI runs with `--include-partial-messages` and the adapter reads its `stream_event` lines.
  - `native`: the call is made with `stream: true` and `stream_options.include_usage: true`; the adapter reads the
    server-sent events.
  - `antigravity`: the thought and message chunks the adapter already receives are reported as they arrive.
- **The channel port gets the draft.** A new interface beside `Channel` shows an answer while it is written at an
  address. A channel that implements it streams; the Telegram channel implements it. The engine and the agent do not
  learn which channel it is.
- **The agent streams every turn it answers in such a channel.** From the start of a turn until its outcome is sent, it
  shows a draft: the thinking while the model thinks, then the answer as it grows. One draft call is on its way at a
  time; when it returns, the latest state is sent if it changed. The final message is sent as today and replaces the
  draft. The greeting of a version streams too: it is a turn in the owner's private chat.
- **The Telegram channel draws the draft.** With `sendRichMessageDraft` (question 2), one draft identifier per turn,
  Telegram's thinking block with one short line (question 1), the text formatted exactly as the final message, the
  message being written of a long answer (question 4), a draft sent again after `DUQ_TELEGRAM_DRAFT_REFRESH` seconds
  without one (question 5), and the wait of a `429` (question 6).
- **Configuration.** `DUQ_TELEGRAM_THINKING_LENGTH` and `DUQ_TELEGRAM_DRAFT_REFRESH` are added to
  `deploy/.env.example` and `deploy/compose.yaml`; the core refuses to start without them.

## What is stored

Nothing new. A draft is a picture of a turn in progress, not a fact of the conversation: the journal (`A-6`) keeps, as
today, `model.replied` with the whole message once the model has finished, and nothing of a half-written answer. A
draft's identifier is the `seq` of the turn's `input.received`, so it needs no state of its own. Nothing crosses a
process boundary, so there is no bus message (`A-5`, `A-16`).

## Deliberately absent

- A stream in a group chat: Telegram's drafts exist for private chats only, and the core answers in private chats only.
- The stop button of a draft (`can_stop`): stopping a turn is the capability `stop-and-steer`.
- A typing indicator (`sendChatAction`): the draft's own thinking block shows that Duq is working, from the start of
  the turn.
- A translation or a summary of the reasoning by another model call; the thinking line is the model's own words.
- A stream of the summarising call of a compaction: the draft keeps showing the thinking block meanwhile.
- A pause, an interval or a minimum size between drafts: the next draft goes when Telegram has answered the last one.
- A retry of a failed draft call other than the wait of a `429`.
- An edited ordinary message as the live answer (`editMessageText`): it lands in the chat as a message, counts against
  the limit of about one message per second in a chat, and has to be deleted at the end.
- Any change of what the journal, the inbox or the bus hold.

## Capabilities

### New Capabilities

- `live-answer`: the owner sees the answer in the private chat as it is written, preceded by a short line of the
  model's thinking; every engine adapter reports a call's message as it is written.

### Modified Capabilities

None. The final message, its splitting and its formatting stay as `telegram-text-turn` and the parallel formatting
change state them; the journal stays as `architecture` states it.

## Impact

- Code: `internal/engine` (the watcher of a call), `internal/engine/claude`, `internal/engine/native`,
  `internal/engine/antigravity`, `internal/channel` (the draft interface), `internal/channel/telegram`,
  `internal/agent`, `cmd/duq` (the two variables).
- Configuration: `deploy/.env.example`, `deploy/compose.yaml`.
- Dependencies: none new; `telego` v1.14.0, already in `go.mod`, has `SendMessageDraft`, `SendRichMessageDraft`,
  `SendRichMessage` and `InputRichBlockThinking`.
- Order: the Telegram part follows the parallel change of the formatting of answers, whose way of formatting the draft
  reuses (question 2).

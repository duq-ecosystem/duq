## Context

Today a turn shows the owner nothing until `deliver` sends the whole answer with `sendMessage`. Every engine adapter
returns one `engine.Reply` at the end of `Step`; the agent appends `model.replied` and `turn.finished`, then sends the
outcome and appends `answer.delivered`. The engine runs inside the core and so does the Telegram channel, so nothing of
a live answer crosses a process boundary (`A-5`): there is no bus message to declare (`A-16`). The open questions the
owner answers are at the top of `proposal.md`; this design follows the recommended option of each and names where
another answer would change it.

### What Telegram offers (checked against the Bot API 10.5 of 22 November 2026)

- **Drafts, made for this.** [`sendMessageDraft`](https://core.telegram.org/bots/api#sendmessagedraft) "stream[s] a
  partial message to a user while the message is being generated"; its `chat_id` is "the target private chat"; `text`
  is 0–4096 characters, and an empty text shows a "Thinking…" placeholder;
  `draft_id` is non-zero, and "changes to drafts with the same identifier are animated". The draft "is ephemeral and
  acts as a temporary 30-second preview - once the output is finalized, you must call sendMessage with the complete
  message to persist it". Added in Bot API 9.3 (31 December 2025), opened to all bots in 9.5 (1 March 2026), empty
  text allowed in 10.0 (8 May 2026) — [changelog](https://core.telegram.org/bots/api-changelog).
- **Rich drafts.** [`sendRichMessageDraft`](https://core.telegram.org/bots/api#sendrichmessagedraft) does the same
  for a rich message and is finalised by [`sendRichMessage`](https://core.telegram.org/bots/api#sendrichmessage)
  (Bot API 10.1, 11 June 2026, "stream AI-generated replies with seamless rich formatting"). A rich message is given
  as exactly one of `markdown`, `html` or `blocks`; its
  [Markdown](https://core.telegram.org/bots/api#rich-markdown-style) "is compatible with GitHub Flavored Markdown where
  possible and can contain arbitrary HTML"; its [limits](https://core.telegram.org/bots/api#rich-message-limits) are
  32 768 UTF-8 characters and 500 blocks.
- **The thinking block.** [`InputRichBlockThinking`](https://core.telegram.org/bots/api#inputrichblockthinking),
  the tag `<tg-thinking>`, is "a block with a 'Thinking…' placeholder" that has a `text` field, and "may be used only in
  sendRichMessageDraft; therefore, it can't be received in messages". So a short line of thinking can be shown in
  Telegram's own thinking block, and it never reaches the final message. Plain drafts have only the empty-text
  placeholder.
- **Groups.** Both draft methods take a private chat only; there is no stream in a group.
- **Stop button.** `can_stop` and `keep_on_stop` (Bot API 10.3, 24 August 2026) show a stop button and deliver
  [`MessageGenerationStopped`](https://core.telegram.org/bots/api#messagegenerationstopped); not used here
  (`stop-and-steer`).
- **Limits.** The [FAQ](https://core.telegram.org/bots/faq#my-bot-is-hitting-limits-how-do-i-avoid-this): "In a single
  chat, avoid sending more than one message per second. We may allow short bursts that go over this limit, but
  eventually you'll begin receiving 429 errors." Neither the FAQ nor the methods state a limit of drafts. A `429` names
  the seconds to wait in [`ResponseParameters.retry_after`](https://core.telegram.org/bots/api#responseparameters).
- **The other way.** [`editMessageText`](https://core.telegram.org/bots/api#editmessagetext) edits a sent message
  (text 1–4096, or `rich_message`). A message sent and then edited lands in the chat at once, counts as a message, and
  must be deleted or turned into the answer at the end. Rejected in D-1.
- **The library.** `telego` v1.14.0, already in `go.mod`, implements Bot API 10.5: `Bot.SendMessageDraft`,
  `Bot.SendRichMessageDraft` (`SendRichMessageDraftParams{ChatID, DraftID, RichMessage, ...}`), `Bot.SendRichMessage`,
  `InputRichMessage{Markdown, ...}`, `InputRichBlockThinking`, and `ta.Error.Parameters.RetryAfter`.

### What each engine delivers incrementally

| Adapter | Today | What it can report | Source |
|---|---|---|---|
| `claude` | Reads whole `assistant` lines and the `result` line of `claude -p --output-format stream-json`. | With `--include-partial-messages` the CLI writes `stream_event` lines that wrap the raw Messages API events: `content_block_start` (`thinking` or `text`), `content_block_delta` with `thinking_delta` or `text_delta`, `content_block_stop`, `message_stop`. On Claude 5 models `display` defaults to `"omitted"`: a thinking block streams one `thinking_delta` with an empty `thinking`, then its signature — so the adapter learns that the model thinks, never what. | [CLI reference](https://code.claude.com/docs/en/cli-reference), [streaming output](https://code.claude.com/docs/en/agent-sdk/streaming-output), [thinking display](https://platform.claude.com/docs/en/build-with-claude/thinking#controlling-thinking-display) |
| `native` | One `POST /chat/completions` with `stream: false`. | With `stream: true` the provider sends server-sent events of `chat.completion.chunk`: `choices[0].delta.reasoning_content` ("for thinking mode only"), `choices[0].delta.content`, a final chunk with `finish_reason`; with `stream_options.include_usage: true` the last chunk before `data: [DONE]` carries the usage. | [DeepSeek chat completion](https://api-docs.deepseek.com/api/create-chat-completion) |
| `antigravity` | Collects `agent_thought_chunk` and `agent_message_chunk` of `session/update` notifications in `SessionUpdate` and returns them when `session/prompt` answers. | The chunks already arrive one by one during the prompt: "A streamed chunk of the Agent's response" / "of the Agent's reasoning". | [ACP prompt turn](https://agentclientprotocol.com/protocol/prompt-turn) |

Checked on this machine with Claude Code 2.1.335 and `claude-opus-5-5`, the flags the adapter uses plus
`--include-partial-messages`:

- A prompt that made the model think gave `content_block_start` of type `thinking` and `thinking_delta` events with
  an empty text. Passing `--settings '{"showThinkingSummaries":true}'` changed nothing: that setting is documented for
  interactive sessions, and the CLI has no flag of the thinking display.
- A call with two text blocks (text, thinking, text) gave a `result` equal to the last text block only, while the
  text deltas of the call held both. So "the text written so far" is not the concatenation of all deltas on this
  adapter (D-3).

## Goals / Non-Goals

**Goals:**

- One mechanism for every engine and every channel that can show drafts; the engine and the agent stay ignorant of
  Telegram (`A-11`, `A-2`).
- Pacing from events and Telegram's own answers only; the one timer (D-7) is named as the owner's decision.
- The journal, the inbox and the bus unchanged.

**Non-Goals:**

- Stopping or steering a turn (`stop-and-steer`), groups (`group-chats`), tool progress (no tools yet).
- The formatting of the final message: the parallel formatting change owns it; this change reuses it (D-6).

## Decisions

### D-1. Telegram's drafts, not an edited message

The draft is the API's own mechanism for "a message while it is generated": it is ephemeral, it is animated between
updates of one identifier, it disappears when the final message is sent, and it has the thinking block. An edited
message would put a message in the chat at once, count against the one-message-per-second guidance on every edit, need
deleting or rewriting at the end, and survive a crash of the core as a half answer. Rejected.

### D-2. What "thinking" can be on each engine

The thinking line is the latest non-empty line of the reasoning the engine has reported. `native` (on a model that
thinks) and `antigravity` report words; `claude` on Opus reports that the model thinks but no words, so it shows the
thinking block alone. Asking the model to write its reasoning into the answer text is not done: it changes the answer,
and some models refuse it (the thinking docs above). A second model call that summarises the reasoning is not done
either (proposal, "Deliberately absent").

### D-3. The engine port: a watcher of the call's message

`engine.Request` gets one field:

```go
// Watch, when set, receives the model's message as it stands each time the runtime has written more of it: a
// reasoning part with the reasoning so far, when the model has thought, then a text part with the text so far as the
// Reply would hold it if the call ended there. It is called in order, never after Step has returned, and must not
// block.
Watch func(dialog.Message)
```

- A snapshot, not a delta: the Claude CLI's reply holds the last text block only (Context), so only the adapter knows
  what "the text so far" is. With snapshots no adapter needs a "start over" signal, and the agent never reassembles
  text.
- A message with a reasoning part and no text part means "thinking"; an empty reasoning part means "thinking, no words"
  (`claude`). A thinking block that starts after text, on `claude`, makes the next snapshot reasoning-only: that text
  would not be in the reply.
- A field, not a new method: every adapter implements it, the interface keeps two methods (`A-4`), and the callers
  that want nothing (compaction, the sign-in check of `claude`) leave it nil.
- Per adapter:
  - `claude`: `start` adds `--include-partial-messages`. `call` handles `stream_event` lines beside the lines it reads
    today: `content_block_start` of type `thinking` starts a thinking block (the text so far becomes empty) and
    reports; `thinking_delta` appends to the reasoning and reports; `content_block_start` of type `text` empties the
    text so far; `text_delta` appends and reports. The reply is still built from the `result` line and the `assistant`
    lines, as today; the reasoning of the reply is the reasoning reported.
  - `native`: the request sets `stream: true` and `stream_options: {include_usage: true}`. A `200` body is read as an
    event stream by the [WHATWG server-sent events](https://html.spec.whatwg.org/multipage/server-sent-events.html#event-stream-interpretation)
    rules the adapter needs: lines read with `bufio.Reader` (no line-length bound), a line starting with `:` and an
    empty line ignored, a `data:` line carrying one chunk, `data: [DONE]` ending the stream. Each chunk appends
    `reasoning_content` and `content` and reports; `finish_reason` and `usage` are taken from the chunks that carry
    them. The collected values go through today's `reply` checks unchanged (finish reasons, empty text, missing
    usage). A stream that ends without `[DONE]` is an error `the model provider's stream ended early.`. Statuses other
    than `200` are handled as today. A library of server-sent events (for example `tmaxmax/go-sse`) was considered
    and not taken: the part of the standard used is the `data:` line, and a dependency for it is more code than the
    reading.
  - `antigravity`: `SessionUpdate` appends the chunk as today and then reports the call's snapshot; it already runs
    under the runtime's lock, which is why `Watch` must not block.

### D-4. The channel port: drafts

`internal/channel` gets a second interface beside `Channel` (`A-4`), and an error value:

```go
// Drafts shows an answer at an address while it is written.
type Drafts interface {
	// Draft shows the message as it stands as the draft id at the address: a message without text as thinking, its
	// reasoning as the thinking line. A draft of the same id replaces the last one; a message sent to the address ends
	// it.
	Draft(ctx context.Context, address string, id int64, m dialog.Message) error
	// Refresh is how long a draft may go without being shown again before the platform drops it.
	Refresh() time.Duration
}

// Slow is the error of a platform that asks to wait before the next draft.
type Slow struct{ After time.Duration }
```

The agent finds the drafts of a channel with a type assertion when it is built, as the installer finds `Pairing`. A
channel without drafts answers as today; that is the absence of a capability of the channel, not a degraded mode of
one that has it.

### D-5. The agent: one drafter per turn

A new file `internal/agent/live.go` holds the drafter of a turn:

- `step` makes `call, cancel := context.WithCancelCause(ctx)` and, when the turn's channel has drafts, starts the
  drafter with the turn's address, the `seq` of its `input.received` as the draft id, and `cancel`. The compaction and
  the model call both run under `call`, so the thinking block shows from the turn's start, also during a compaction.
- The model call gets `Watch`: it stores the latest message under a mutex and puts a signal into a channel of capacity
  one, without blocking (the pattern of `wake`).
- The drafter's loop: send the empty message once at its start; then wait for the signal, the refresh timer (D-7) or
  its end; take the latest message and call `Draft`; on `channel.Slow`, wait `After` and send the latest message; on any
  other error, `cancel(errDraft{err})` and end; after a call that returned, reset the refresh timer to `Refresh()`.
  States reported while a call was on its way are not sent; only the latest is. There is never more than one call.
- `step` stops the drafter before it returns and waits for it, so no draft is sent after the turn's outcome. A
  `turn.finished` follows as today; `deliver` sends the outcome with `Send`, which ends the draft in the chat.
- When the step ends with `ctx` ended (the core stops), nothing is appended, as today. When it ends with
  `context.Cause(call)` an `errDraft`, the turn finishes with the error
  `the live answer could not be shown: <error>`. A compaction ended that way finishes the turn with that error, not
  with `context compaction failed`.
- `Start`, `deliver` and the order of turns are unchanged; a restart has no drafter to resume.

### D-6. The Telegram channel draws the draft

- Method: `SendRichMessageDraft` with `DraftID` the turn's `seq`, `ChatID` the address, `CanStop` false; the final
  message stays whatever the formatting change sends. Under question 2 A that is `SendRichMessage` with the same
  `InputRichMessage{Markdown: ...}` as the draft's text. Under 2 B both become `SendMessageDraft` and `SendMessage` with
  the same entities.
- Thinking (no text in the message): the Markdown is `<tg-thinking>` + the line + `</tg-thinking>`; the line is the
  latest non-empty line of the reasoning part, with `&`, `<`, `>` escaped as entities, cut to
  `DUQ_TELEGRAM_THINKING_LENGTH` characters (runes) whose last is `…` when it was longer; without reasoning words the
  tag is empty, which Telegram shows as its placeholder.
- Answer: the text goes through the very function that makes the final message of a text, and the draft shows the last
  piece of it by the same split the final send uses. The function must accept any beginning of an answer: an unclosed
  `**` or code fence is text until it is closed (GitHub Markdown parsing leaves it literal); a renderer that rejects a
  beginning (for example `parse_mode` MarkdownV2 on the raw text) cannot be used for drafts, which is a constraint on
  the formatting change.
- A `429` is returned as `channel.Slow{After: retry_after seconds}`; every other error is returned as it is, through the
  existing caller that hides the token.
- `Refresh()` returns `DUQ_TELEGRAM_DRAFT_REFRESH`.

### D-7. Pacing, and the one timer

- The pace of drafts is the pace of Telegram's answers: the next call goes when the last one has returned (D-5).
  That is driven by two events, "more of the message was written" and "Telegram answered".
- `429`: the wait is the API's own `retry_after` (question 6).
- The refresh timer (question 5): a `time.Timer` of the drafter, reset after every draft that returned, firing a
  resend of the latest message after `DUQ_TELEGRAM_DRAFT_REFRESH` seconds without a draft. It exists only because the
  draft expires after 30 seconds and no event comes while Claude thinks silently. Without the owner's yes to question
  5 A it is removed, with its variable and its requirement.
- Tests wait on timers inside `testing/synctest` bubbles (the standard library's fake clock), never with `sleep`.

### D-8. Configuration

| Variable | `.env.example` | Rule | Read by |
|---|---|---|---|
| `DUQ_TELEGRAM_THINKING_LENGTH` | `120` | integer above 0 | the Telegram adapter's `readVariables` |
| `DUQ_TELEGRAM_DRAFT_REFRESH` | `20` | seconds, integer above 0 and below 30 | the Telegram adapter's `readVariables` |

Both are required (`required,notEmpty`) and named in an error, as `DUQ_TELEGRAM_POLL_TIMEOUT` is; both are passed in
`deploy/compose.yaml`. The installer writes them from `.env.example` like every variable.

### D-9. Tests

`A-14` forbids an imitation of Telegram, a runtime or a provider, so:

- Unit tests beside the code cover the pure parts: the thinking line, the escaping and the cut; the draft's text of a
  long answer; the drawing of an unclosed mark; the Claude `stream_event` lines to snapshots (literal JSON lines, as
  `process_test.go` does); the provider's chunks to snapshots and to the reply (literal event-stream text read through
  the same reader); the `429` to `channel.Slow`.
- The drafter is tested in `internal/agent` with a plain function as its `Draft` (a test of the agent's own loop,
  holding no behaviour of Telegram) inside `testing/synctest`: one call at a time, latest state wins, refresh after the
  pause, no draft after the stop, the cause of a failed draft.
- "Engine reports the text before the reply" is verified on production for each adapter, as the other scenarios of
  the engine contract are: the pipeline calls no real model (`A-14`).
- The user's path, the drafts in the chat, is verified on production in Telegram (the owner's account in Telegram
  Web), per scenario.

## Risks / Trade-offs

- [Telegram limits drafts it does not document] → The pace is one call per answer of Telegram, a `429` is waited out
  with Telegram's own number, and production verification watches for `429` in the log on a long answer.
- [The draft's parser rejects a beginning of the Markdown the final message accepts] → The "unclosed mark" scenario is
  verified on production; a rejection fails the turn with Telegram's error, visibly (question 7), and the cause is fixed
  in the renderer, not hidden.
- [Telegram Web shows drafts differently from the mobile app] → Verified on Telegram Web, which production
  verification uses; noted in the verification record if a client differs.
- [A draft call that hangs blocks the next drafts] → It is bounded by the turn's context like every call of the turn;
  the engine's own time limit ends the turn.
- [More calls to Telegram per turn] → Bounded by Telegram's answer time; the drafts carry the whole text so far, at
  most one message's worth.

## Migration Plan

The two variables are new and required: `deploy/.env.example` gets them with their values. The installer builds the
new `.env` from the lines of `.env.example`, taking a value missing from the existing `.env` from `.env.example`
(`internal/install/config.go`), so the deployment's run of it adds them. Rollback is the deployment of the previous commit; nothing is stored, so nothing is migrated back.

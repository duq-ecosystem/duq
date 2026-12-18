## Context

Today a turn shows the owner nothing until `deliver` sends the whole answer. Every engine adapter returns one
`engine.Reply` at the end of `Step`; the agent appends `model.replied` and `turn.finished`, then `deliver` sends the
outcome: through `shown` (`internal/agent/silence.go`, `chosen-silence`), which withholds an answer that is the marker
`NO_REPLY` and strips a marker line, and through the Telegram adapter's `format` and `split`
(`internal/channel/telegram/markdown.go`, `formatted-answers`), which turn the Markdown into a text with `entities` and
cut it into messages of at most 4096 UTF-16 units, keeping the formatting. The engine and the Telegram channel run
inside the core, so nothing of a live answer crosses a process boundary (`A-5`): there is no bus message (`A-16`).

The owner's decisions (17.12.2026): Telegram's drafts for AI bots, private chats only; drafts driven only by the
engine's events, bounded by Telegram's published limit and its `retry_after`, no timer of Duq's; the real text of the
thinking from all three engines in Telegram's thinking block, never in the final message; a turn that fails leaves only
its failure; a silent answer shows no text; everything else the owner observes follows the practice of Telegram's
documentation and of real implementations, read in their source.

The owner's revision (17.12.2026), after production showed a thought of 170–450 characters arriving whole, often less
than a second before the first word of the answer, so that it only flashed: the thinking block stays above the growing
answer for the whole turn, in one rich draft, and never in the final message; the thought is the latest paragraph in
full, with no length setting; the answer in the rich draft is made from the same goldmark parse as the final message's
entities, so both show the same formatting.

### What Telegram offers (Bot API 10.5 of 22 November 2026)

- [`sendMessageDraft`](https://core.telegram.org/bots/api#sendmessagedraft): `chat_id` is "the target private chat";
  `draft_id` non-zero, "changes to drafts with the same identifier are animated. Otherwise, the draft is replaced
  without animation"; `text` 0–4096 characters "after entities parsing" with `parse_mode` **or `entities`**; "Pass an
  empty text to show a 'Thinking…' placeholder"; the draft "acts as a temporary 30-second preview".
- [`sendRichMessageDraft`](https://core.telegram.org/bots/api#sendrichmessagedraft): the same for an
  `InputRichMessage`, given as exactly one of `markdown`, `html` or `blocks`; no `entities`.
- [Rich message limits](https://core.telegram.org/bots/api#rich-message-limits): "Up to 32768 UTF-8 characters in the
  rich message text", "Up to 500 blocks, including nested blocks", "Up to 16 levels of nested formatting and blocks".
- [`RichText`](https://core.telegram.org/bots/api#richtext): a String for plain text, an Array of `RichText`, or a
  typed text: `RichTextBold`, `RichTextItalic`, `RichTextStrikethrough`, `RichTextCode`, `RichTextUrl` (`text`, `url`)
  among others. Blocks: `InputRichBlockParagraph` (`text`), `InputRichBlockPreformatted` (`text`, `language`),
  `InputRichBlockBlockQuotation` (`blocks`).
- [`InputRichBlockThinking`](https://core.telegram.org/bots/api#inputrichblockthinking): `type` `thinking` and a
  `text` (`RichText`); "may be used only in sendRichMessageDraft". The plain draft has only the empty-text placeholder.
  The [features page](https://core.telegram.org/bots/features#streaming-replies) lets a bot "update a draft with
  regular text or richly formatted content".
- [AI features for bots](https://core.telegram.org/api/bots/ai): a draft is removed "message_typing_draft_ttl (30)
  seconds after [it is] received, or when receiving a normal message within the same chat", whichever comes first; a
  draft of another identifier is a second draft beside the first, which "not all Telegram clients" render. The limit,
  "per peer", shared by `sendMessageDraft` and `sendChatAction`: "Max 20 calls in 5 seconds", "Max 40 calls in 30
  seconds"; beyond it `FLOOD_WAIT` (Bot API: `429` with
  [`retry_after`](https://core.telegram.org/bots/api#responseparameters)); "the server may still send short cool-down
  FLOOD_WAITs (at most 3 seconds) … make sure to respect them"; and it recommends "locally ratelimiting calls to avoid
  exceeding the chosen limits".
- Nothing in Telegram's documentation says how to stream past 4096 characters, nor what to do with a failed draft.
- `telego` v1.14.0 (`go.mod`): `Bot.SendMessageDraft(SendMessageDraftParams{ChatID, DraftID, Text, Entities})`,
  `Bot.SendRichMessageDraft(SendRichMessageDraftParams{ChatID, DraftID, RichMessage})`,
  `InputRichMessage{Blocks}`, `InputRichBlockThinking{Type, Text}` with `RichTextPlain`, `ta.Error{ErrorCode,
  Parameters.RetryAfter}`.

### What the real implementations do (source read at the commit named)

| Question | grammY `@grammyjs/stream` `c8b2fc9` | Hermes Agent `5fc5c88` | swift-claw `7947501` | OpenClaw `5a1c3ff` |
|---|---|---|---|---|
| Mechanism | `sendMessageDraft` with the final message's `entities` (`src/stream.ts:768-788`) | `sendMessageDraft` in private chats (`plugins/platforms/telegram/adapter.py:3735-3740`) | `sendRichMessageDraft` with `<tg-thinking>` (`Sources/ClawTelegram/Client/TelegramProgressRenderer.swift:47-48`) | edited message (`extensions/telegram/AGENTS.md:18`, "Never use `sendMessageDraft`") |
| Pace | next draft when the last returned, latest state only (`src/stream.ts:760-795`) | 0.8 s interval, plus the 20/5 s and 40/30 s budget per chat (`plugins/platforms/telegram/telegram_draft_budget.py:19`) | 250 ms poll, 1.25 s between drafts | 1 s throttle (`extensions/telegram/src/draft-stream.ts:46`) |
| Longer than 4096 | sends the full message with `sendMessage`, goes on with the next draft id (`src/stream.ts:686-717`, `766-776`) | sends settled parts as messages, the rest stays the draft (`gateway/stream_consumer.py:850-916`) | the draft is the prefix up to the limit, the rest at the end (`Sources/ClawTelegram/Client/TelegramRichDraftStreamer.swift:48-53`) | the preview is the first page, the rest at the end (`extensions/telegram/src/draft-stream.ts:443-473`) |
| `429` | none of its own | skips drafts without a call until `retry_after` (`plugins/platforms/telegram/telegram_flood_window.py:23-38`) | holds the chat for `retry_after`, drafts skipped (`TelegramRichDraftStreamer.swift:43-46`, `84-85`) | keeps the text for the next update (`src/channels/draft-stream-loop.ts:69-71`) |
| Other draft error | the stream rejects, the whole call fails (`src/stream.ts:796-800`) | drafts off, falls back to an edited message | swallowed | retried 3 times, then the preview stops |
| Thinking | none | not in drafts | the latest reasoning item, its first 160 characters (`Sources/ClawCore/Progress/TurnProgressSnapshot.swift:87`, `Sources/ClawGateway/Progress/TurnProgressState.swift:114`) | a separate preview |
| Silence | — | — | — | partial text held while it is a prefix of `NO_REPLY` (`src/auto-reply/reply/streaming-directives.ts:180-191`) |

## Goals / Non-Goals

**Goals:** one mechanism for every engine and every channel with drafts, the engine and the agent ignorant of Telegram
(`A-11`, `A-2`); drafts driven by events and Telegram's answers only; the journal, the inbox and the bus unchanged.

**Non-Goals:** stopping or steering a turn (`stop-and-steer`), groups (`group-chats`), tool progress (no tools yet).

## Decisions

### D-1. The engine port: a watcher of the call's message

`engine.Request` gets one field:

```go
// Watch, when set, receives the model's message as it stands each time the runtime reports progress: a reasoning part
// with the reasoning so far once the model has started to think, then a text part with the text so far as the Reply
// would hold it if the call ended there. It is called in order, never after Step has returned, and must not block.
Watch func(dialog.Message)
```

A snapshot, not a delta: the Claude CLI's reply holds its last text block only, so only the adapter knows what "the
text so far" is, and the agent never reassembles text. A field, not a method: every adapter implements it and the
callers that want nothing leave it nil (`A-4`). A report may repeat the last one: a runtime's sign that the model is
still thinking is an event too (D-5).

- `claude`: `start` adds `--include-partial-messages` and `--thinking-display summarized`. The second flag is how the
  official Agent SDK passes its option `thinking.display` to the CLI
  ([`subprocess_cli.py#L1003-L1019`](https://github.com/anthropics/claude-agent-sdk-python/blob/8433741e03643a585fa2b98991a67a2fd44fb51f/src/claude_agent_sdk/_internal/transport/subprocess_cli.py#L1003-L1019));
  without it Claude 5 models stream thinking blocks with an empty text
  ([thinking display](https://platform.claude.com/docs/en/build-with-claude/thinking#controlling-thinking-display)).
  Checked on this machine with Claude Code 2.1.335 and `claude-opus-5-5`: a thinking block streams
  `content_block_start` of type `thinking`, `thinking_delta` events with the words of the summary, `system` lines of
  subtype `thinking_tokens` between them, then `content_block_start` of type `text` and `text_delta` events; the
  `result` is the last text block. `call` reads, beside what it reads today:
  - `stream_event` `content_block_start` of type `thinking`: the model thinks; the text so far is emptied (the reply
    will hold a later text block); report.
  - `stream_event` `content_block_start` of type `text`: the text so far is emptied; no report.
  - `thinking_delta`: appended to the reasoning; report. `text_delta`: appended to the text; report.
  - `system` `thinking_tokens`: report (the model still thinks, documented "for progress display",
    [SDKThinkingTokensMessage](https://code.claude.com/docs/en/agent-sdk/typescript#sdkthinkingtokensmessage)).
  The reply is still built from the `result` line and the `assistant` lines; its reasoning is now the summary's words.
- `native`: the request sets `stream: true` and `stream_options: {include_usage: true}`
  ([DeepSeek chat completion](https://api-docs.deepseek.com/api/create-chat-completion),
  [thinking mode](https://api-docs.deepseek.com/guides/thinking_mode): `delta.reasoning_content`). A `200` body is read
  by the [WHATWG event-stream rules](https://html.spec.whatwg.org/multipage/server-sent-events.html#event-stream-interpretation)
  the provider uses: lines read with `bufio.Reader`, a `data:` line carries one chunk, `data: [DONE]` ends the stream,
  every other line is ignored. Each chunk appends `reasoning_content` and `content` and reports; `finish_reason` and
  `usage` are taken from the chunks that carry them; the collected values go through today's checks unchanged. A
  stream that ends without `[DONE]` is the error `the model provider's stream ended early.`. Other statuses are handled
  as today.
- `antigravity`: `SessionUpdate` appends an `agent_thought_chunk` or `agent_message_chunk` as today, then reports the
  call's snapshot ([ACP prompt turn](https://agentclientprotocol.com/protocol/prompt-turn)). It runs under the
  runtime's lock, which is why `Watch` must not block.

### D-2. The channel port: drafts

```go
// Draft is an answer while it is written: the model's thinking so far and its text so far.
type Draft struct {
	// Text is Markdown as Send takes it; empty while the model has written no words of the answer.
	Text string
	// Thinking is the model's reasoning so far; shown above Text.
	Thinking string
}

// Drafts shows answers at an address while they are written.
type Drafts interface {
	// Draft shows d as the draft id at the address, in place of the last draft of that id; a message sent to the
	// address ends it. It returns ErrDraftLater, having shown nothing, when the platform's limits allow no draft now.
	Draft(ctx context.Context, address string, id int64, d Draft) error
}

// ErrDraftLater is the outcome of a draft the platform's limits do not allow now; a later one may be shown.
var ErrDraftLater = errors.New("the platform allows no draft now")
```

The agent finds the drafts of a channel with a type assertion, as the installer finds `Pairing`. A channel without
drafts answers as today: the absence of a capability of the channel, not a degraded mode of one that has it.

### D-3. The agent: one drafter per turn, driven by events

A new file `internal/agent/live.go`:

- `step` makes `call, cancel := context.WithCancelCause(ctx)`; the compaction and the model call run under `call`.
  When the turn's channel has drafts, `step` starts a drafter with the turn's address, the `seq` of its
  `input.received` as the draft id, and gives the model call `Watch` = the drafter's `watch`.
- `watch` stores the message under a mutex and puts a signal into a channel of capacity one without blocking (the
  pattern of `wake`). The channel starts holding one signal: the start of the turn is the first event.
- The drafter's loop: wait for the signal or the stop; take the latest message; call `Draft`. `ErrDraftLater`: nothing;
  the next signal tries again. Any other error: `cancel(errDraft{err})` and end. A message reported while a call was
  on its way left a signal, so the next call carries the latest state; the states between are never sent. There is
  never more than one call, and no timer: a draft is sent only on the start of the turn and on a report.
- `step` closes the stop and waits for the drafter before it returns, after the model call has returned; a call on its
  way completes, so no draft follows the outcome. `deliver` then sends the outcome with `Send`, which ends the draft in
  the chat; a withheld answer sends nothing, and its thinking draft disappears by itself within 30 seconds.
- The cause: `failure(call, err)` returns `the live answer could not be shown: <error>` when `context.Cause(call)` is an
  `errDraft`, whatever the engine returned, else the error as today; a compaction cut that way finishes the turn with
  it, not with `context compaction failed`. When `ctx` itself ended (the core stops), nothing is appended, as today.
- The draft of a message (`draftOf`): `Text` is the text part of the message passed through `shown`, unless `held`
  (D-6); `Thinking` is the reasoning part, always. A compaction runs without a watcher, so the draft keeps the start's
  placeholder meanwhile, and Telegram drops it after 30 seconds without a report.

### D-4. The Telegram channel draws the draft

- Nothing to show — `Text` empty and `Thinking` without words, or an answer whose first message has no characters yet
  (a lone `#`): `SendMessageDraft` with an empty text, the "Thinking…" placeholder.
- Otherwise one `SendRichMessageDraft{ChatID, DraftID, RichMessage{Blocks}}`. The blocks are, in order:
  - once `Thinking` has words, `InputRichBlockThinking{Type: "thinking", Text: RichTextPlain(line)}`: the line is the
    latest paragraph (the text after the last empty line that has words after it), trimmed, in full. `blocks`, not
    `markdown`, so that the reasoning is never parsed;
  - the answer's blocks, `rich(split(format(Text), richLimit)[0])` — the very blocks of the first final message
    (D-12).
- The one bound of the line is Telegram's: the line's characters (runes) and the characters of the answer's first
  message together are at most `richLimit`, 32768, the first limit of
  [Rich message limits](https://core.telegram.org/bots/api#rich-message-limits); a longer line is cut to the characters
  that fit, `…` the last of them. The answer's first message may fill the limit; then no character is left and the
  draft is the answer alone, without a thinking block.
- `rich` takes the text and entities `format` made, which obey the Bot API's nesting (no entity crosses another, code
  and pre contain none, no link or quotation contains another), and walks them in the order of their offsets, an outer
  entity before one it contains:
  - `pre` → `InputRichBlockPreformatted{Text: plain, Language}`, a block of its own;
  - `blockquote` → `InputRichBlockBlockQuotation{Blocks: [InputRichBlockParagraph{its text}]}`, a block of its own;
  - `bold`, `italic`, `strikethrough`, `code` → `RichTextBold`, `RichTextItalic`, `RichTextStrikethrough`,
    `RichTextCode` over the rich text of what they contain; `text_link` → `RichTextUrl{URL}`;
  - every other character is plain text (`RichTextPlain`; several pieces are a `RichTextList`), in an
    `InputRichBlockParagraph` for each stretch between the pre-formatted and quotation blocks, without the line ends at
    the edges of the stretch, which are the empty line between blocks in the plain message.
  An entity of another type, or one that crosses another, is an error of the draft (fail fast, D-8): `format` makes
  none.
- What each Markdown mark becomes is decided once, in `format`; the draft adds no rule of its own. Headings are bold,
  lists, task boxes and the thematic break are text, a table is a pre-formatted block, a link that is not a web address
  is its text and the address in parentheses, as in the final message. What the rich form cannot show identically:
  - the empty line between a paragraph and a pre-formatted block or a quotation is, in the rich draft, the space between
    two blocks, which the client draws;
  - a pre-formatted block and a quotation are blocks of a rich message, drawn by the client's rich layout, where the
    final message draws them as entities of a message bubble.
  The words, the marks over them and the line breaks are the same. Line ends inside a paragraph are kept in its plain
  text; that the client shows them as line breaks is verified in the real Telegram (tasks 6.2).
- The draft id is the turn's `seq` as `int`.

### D-5. Pace: events, Telegram's limit, Telegram's `retry_after`

- The drafter sends on events only (D-3). The Telegram channel keeps, per chat and in memory, the times of the draft
  calls it made and the time before which a `429` forbade calls. A draft is made only when the chat has had fewer than
  `DUQ_TELEGRAM_DRAFTS_SHORT` calls in the last `DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS` seconds, fewer than
  `DUQ_TELEGRAM_DRAFTS_LONG` in the last `DUQ_TELEGRAM_DRAFTS_LONG_SECONDS`, and no `retry_after` is pending; otherwise
  `Draft` returns `channel.ErrDraftLater` without a call. This is Hermes' rule (the same two windows per chat,
  `telegram_draft_budget.py:19`; a skipped frame is superseded by the next or by the final send,
  `telegram_flood_window.py:1-8`), as Telegram's page asks ("locally ratelimiting calls").
- A `429` to a draft records `now + retry_after` for the chat, logs `telegram draft held` with the seconds, and returns
  `channel.ErrDraftLater`: Hermes and swift-claw
  skip drafts until then (table above); grammY leaves it to a plugin that sleeps, which is a pause of Duq's own and is
  not taken.
- The clock is only read, at a report, never waited on: nothing is sent when nothing happens. Tests give the times as
  values. A draft the limit or a `429` held goes out with the latest state at the next report of the engine; while the
  engine reports nothing more, it is not sent, since the moment the limit allows a call again is a time, and only a clock
  could wait for it.

### D-6. A possible silence marker is held back

`held(text)` in `internal/agent/silence.go`, OpenClaw's rule (`streaming-directives.ts:180-191`): the text without its
leading white space, upper-cased, is empty, a prefix of `NO_REPLY`, or, trimmed, equal to it. While `held`, the draft
has no text, so it shows the thinking. Once not, the draft's text is `shown(text)`: a leading `NO_REPLY\n` and a last
marker line are removed exactly as from the final message. A whole answer `NO_REPLY` is held to the end and withheld.

### D-7. A long answer and a failed turn

- Longer than one message: the draft is the first message of the split (D-4), as OpenClaw and swift-claw show the first
  page while the rest arrives with the final send. grammY and Hermes instead send each full message as soon as it is
  written; that is not taken, because a message sent before the turn has finished stays in the chat when the turn
  then fails (the owner's decision: only the failure stays) and would need a journal event to be sent once (the
  journal keeps nothing of a partial answer). The draft of the first message is sent again on every report, which keeps
  it alive while the rest is written.
- A failed turn: `deliver` sends `Turn failed: <cause>`, a rich message (D-12), which removes the draft; a core that
  restarts runs the interrupted turn again (change `restart-resumes-turn`), and a draft left by the stopped core has
  expired or is replaced by the draft of the turn run again, which has the same identifier.

### D-8. A failed draft

Any error of a draft call but `429` fails the turn (D-3). Of the implementations read, grammY lets the error end the
whole call (`src/stream.ts:796-800`); Hermes falls back to an edited message, swift-claw swallows it, OpenClaw retries
and then stops the preview while the answer goes on — fallbacks and degraded modes the project forbids. The error is
returned through the existing caller that hides the token.

### D-9. Configuration

| Variable | `.env.example` | Rule |
|---|---|---|
| `DUQ_TELEGRAM_DRAFTS_SHORT` | `20` | integer above 0 |
| `DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS` | `5` | integer above 0 |
| `DUQ_TELEGRAM_DRAFTS_LONG` | `40` | integer above 0 |
| `DUQ_TELEGRAM_DRAFTS_LONG_SECONDS` | `30` | integer above 0 |

All are required (`required,notEmpty`), read by the adapter's `readVariables`, named in an error, passed in
`deploy/compose.yaml`; `.env.example` names `https://core.telegram.org/api/bots/ai` beside the limits. The installer
writes them from `.env.example` like every variable.

### D-10. Tests

`A-14` forbids an imitation of Telegram, a runtime or a provider, so:

- Unit tests beside the code: the Claude lines to reports and the arguments of `start` (literal JSON lines); the
  provider's event stream to reports and to the reply (literal text); the Antigravity updates to reports
  (`SessionUpdate` on a runtime with a running call, no process); the thinking line in full and its cut at `richLimit`;
  the order of the blocks; the rich form of every Markdown mark beside the text and entities of the final message; the
  draft of an unclosed mark and of a long answer; the limit and the `429` hold with given times; the `429` error to a hold;
  `held`; `draftOf`; `failure`.
- The drafter in `internal/agent` with a plain function as its `Draft` — the agent's own loop, no behaviour of
  Telegram — in a `testing/synctest` bubble, whose `synctest.Wait` waits for the loop to block: the first draft, one
  call at a time, latest state wins, `ErrDraftLater` is not a failure, an error cancels with `errDraft`, no draft after
  the stop.
- The user's path in the chat and "Engine reports the text before the reply" on each adapter are verified on
  production by a person (`A-13`).
- The Antigravity runtime's failed request (D-11): the `session/update` and `session/prompt` result it wrote, as
  literal JSON decoded into the SDK's types, fed to `SessionUpdate` and to the call's `reply`, no process.

### D-11. The Antigravity runtime's failed request

Found on production in 6.1: the second turn of a kept session failed within 0.35 s with `the engine reported no usage.`
Reproduced with the real `agy` 1.5.32 by cutting its network between two prompts of one session; its frames:

```
> {"id":5,"method":"session/prompt","params":{"prompt":[{"text":"привет","type":"text"}],"sessionId":"S"}}
< {"method":"session/update","params":{"sessionId":"S","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"\n⚠ agent executor error: generating and executing: request failed: Post \"U\": Bad Gateway\n"},"messageId":"step-3"}}}
< {"result":{"stopReason":"end_turn"},"id":5}
```

The runtime writes the failure of its model request as one message chunk and ends the prompt with `end_turn` and no
usage; every prompt whose model request ran ends with its usage. The adapter read the chunk as the answer, so the live
answer showed it as text, and the missing usage as `the engine reported no usage.`, which hid the cause.

The adapter keeps the text of the call's latest message chunk; a prompt that ends with text and no usage fails with
`the Antigravity CLI failed: <that text without the white space around it>`, beside `the Claude CLI failed: T` of the
Claude adapter. The live answer still shows the chunk while the prompt runs, as the runtime sends it before it ends the
prompt; the failure message that follows carries the same text. Not done: telling the chunk from an answer by its
words, which the runtime does not promise.

### D-12. The final message completes the rich draft

Production (build `21d249d`, Telegram Web A) showed the answer twice after a turn: the rich draft, thinking and answer,
stayed on the screen, and the final `sendMessage` arrived below it as a separate message. Before the rich draft the
answer's draft was a `sendMessageDraft` and the final `sendMessage` took its place.

- What Telegram documents. [`sendMessageDraft`](https://core.telegram.org/bots/api#sendmessagedraft): "once the output
  is finalized, you must call sendMessage with the complete message to persist it";
  [`sendRichMessageDraft`](https://core.telegram.org/bots/api#sendrichmessagedraft): "you must call sendRichMessage
  with the complete message to persist it". Neither `sendMessage` nor `sendRichMessage` has a `draft_id`; the
  [MTProto page](https://core.telegram.org/api/bots/ai) has clients delete a draft "when receiving a normal message
  within the same chat", and the [features page](https://core.telegram.org/bots/features#streaming-replies) says
  "sendMessage or sendRichMessage" without pairing them with a kind of draft. The one pairing the Bot API states is a
  rich draft with `sendRichMessage`, and production refutes the plain message for Telegram Web A.
- What the real implementations do: grammY ends `sendRichMessageDraft` with `sendRichMessage`
  (`src/stream.ts:630`, `651` at `c8b2fc9`) and `sendMessageDraft` with `sendMessage` (`src/stream.ts:768`, `782`);
  swift-claw ends its rich drafts (`Sources/ClawTelegram/Client/TelegramRichDraftStreamer.swift:59`) with
  `sendRichMessage` (`Sources/ClawGateway/Services/OutboxDispatcher.swift:168` at `7947501`). Hermes keeps rich
  messages and rich drafts opt-in, because "current clients make rich messages hard to copy as plain text" and
  "Desktop can leave rich draft frames overlaid", and with them on "the final reply still lands via sendRichMessage"
  (`plugins/platforms/telegram/adapter.py:507-510` at `5fc5c88`).
- Taken: the documented pairing. `send` sends every part with `SendRichMessage{ChatID, RichMessage{Blocks}}`, the
  blocks `rich(part)` — the same function and the same parts as the draft's answer (D-4), so draft and final message
  show the same formatting and the final message is the draft without its thinking block. Every text Duq sends goes
  this one way: the answer, the greeting, `Turn failed: ` (which must take the draft's place too) and the fixed
  replies; there is no second sending path.
- Splitting: a long answer is split at `richLimit`, 32768, the first of the
  [Rich message limits](https://core.telegram.org/bots/api#rich-message-limits), counted in UTF-16 units, which are
  never fewer than the characters. Telegram documents no splitting; swift-claw splits a reply into rich messages of
  32768 characters (`Sources/ClawCore/Domain/Delivery/ReplySplitter.swift:8`,
  `Sources/ClawCore/Domain/Support/TelegramMessageLimits.swift:3`), Hermes sends one rich message up to 32768
  (`plugins/platforms/telegram/adapter.py:426`), grammY one rich message of any length. The owner's decision that a
  long answer arrives as several messages stands; the draft shows the first of them (D-7).
- Not done: a plain `sendMessage` after the rich draft, a last plain draft before it, or a fall back to `sendMessage`
  when the rich message fails (swift-claw's `sendPlain`): a refused rich message fails the delivery visibly.

## Risks / Trade-offs

- [A rich message looks, copies and edits unlike a plain message; Hermes reports that clients make it hard to copy as
  plain text] → It is the form the Bot API names for the end of a rich draft; the look and copying are checked in the
  real Telegram (6.4).
- [An answer part of more than 500 blocks, about 250 code blocks or quotations within 32768 characters, is refused by
  Telegram] → The delivery fails visibly, as an undelivered answer does; no answer of a model was seen near it.

- [A client draws a rich block differently from the same entity in a message] → The words and marks are the same; the
  look is verified in Telegram Web and the mobile app (6.2).
- [An answer whose first message holds more than about 500 code blocks or quotations exceeds the 500 blocks of a rich
  message] → Telegram refuses the draft and the turn fails visibly (D-8); no answer of a model was seen near it.
- [Telegram drops a draft after 30 seconds without a report, e.g. during a compaction] → The owner chose events only;
  the next report shows the draft again.
- [`--thinking-display` is not in `claude --help`] → It is the flag the official SDK passes; the CLI's behaviour was
  checked live; a CLI that refuses it fails the call visibly.
- [A client renders drafts differently] → Verified in Telegram Web and the mobile app; a difference is recorded.

## Migration Plan

The four variables are new and required: `deploy/.env.example` gets them with their values, and the installer adds a
variable missing from an existing `.env` from `.env.example` (`internal/install/config.go`). Rollback is the deployment
of the previous commit; nothing is stored, so nothing is migrated back.

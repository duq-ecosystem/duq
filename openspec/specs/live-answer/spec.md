# live-answer Specification

## Purpose

The owner sees Duq's answer in the private chat while the model writes it, the model's latest thought in Telegram's
thinking block above it, and then the final message, a rich message that takes the draft's place; every engine adapter reports a call's message as it is written.

## Requirements

### Requirement: The answer appears as it is written
In a private chat (`"main"` or `"dm:*"`), from the start of a turn until its outcome is sent, the core SHALL show a Telegram draft with one non-zero draft identifier via `sendMessageDraft` / `sendRichMessageDraft`, leaving no draft after the final message. In group sessions (`"group:*"`), the core SHALL NOT send streaming drafts, sending a typing chat action instead.

#### Scenario: Owner sees the answer grow
- **GIVEN** a running core
- **WHEN** the owner sends `Write a story of about 300 words about a duck.` in private chat
- **THEN** before the final message arrives, the chat shows a draft whose text grows at least twice while the model writes, and no draft remains after the final message

#### Scenario: Every engine streams
- **GIVEN** a running core with the engine `claude`, then `antigravity`, then `native`
- **WHEN** the owner sends `Write a story of about 300 words about a duck.` on each in private chat
- **THEN** each time the chat shows a draft whose text grows before the final message arrives

#### Scenario: The greeting of a version streams
- **GIVEN** a core on a version the owner has not been greeted on
- **WHEN** the core starts
- **THEN** the greeting appears in the owner's chat as a growing draft before its final message

#### Scenario: Pipeline: Group turns suppress streaming drafts
- **GIVEN** an allowlisted group turn in `"group:telegram:-1001"` on a channel implementing `Drafts`
- **WHEN** the engine streams reasoning and partial text and returns the final answer
- **THEN** zero `Draft` calls are made for the group turn and only the final reply is sent

### Requirement: The thinking is shown in Telegram's thinking block
While the draft has neither words of reasoning nor anything of the answer to show, it SHALL be `sendMessageDraft` with an
empty text, Telegram's "Thinking…" placeholder. Once the model has written words of reasoning, the draft SHALL be
`sendRichMessageDraft` whose Markdown begins with one `<tg-thinking>` element holding the latest paragraph of the
reasoning in full, its `&`, `<` and `>` written as entities.

#### Scenario: Thinking block before the answer
- **GIVEN** a running core
- **WHEN** the owner sends a message
- **THEN** the chat shows Telegram's "Thinking…" before any words of the answer

#### Scenario: Thinking words on every engine
- **GIVEN** a running core with the engine `claude`, then `antigravity`, then `native`
- **WHEN** the owner sends `How many positive integers below 500 are divisible by 3 or 5 but not by 15? Think it through.`
  on each
- **THEN** each time the thinking block shows the latest paragraph of the model's reasoning whole, before the answer
  starts

#### Scenario: Pipeline: The thinking text is the latest paragraph in full
- **WHEN** the reasoning so far is `First step.\n\nSecond, a < b` and no answer
- **THEN** the draft's Markdown is `<tg-thinking>Second, a &lt; b</tg-thinking>`

### Requirement: The thinking is cut only at Telegram's limit
A draft's Markdown SHALL never be longer than Telegram's published limit of 32768 UTF-16 code units of a rich
message's text, counted whole: the tags of the thinking element, the paragraph as it is written with its entities,
the empty line and the answer's first message. The paragraph SHALL be cut only when the draft would be longer: to
the most characters that fit, `…` the last of them, never inside an entity. When no character fits, the draft SHALL
be the answer alone.

#### Scenario: Pipeline: The thinking is cut only at Telegram's limit
- **WHEN** the latest paragraph of the reasoning and the draft's answer together make a draft longer than 32768
  units
- **THEN** the thinking element holds the paragraph's first characters, `…` the last of them, and the draft's
  Markdown has exactly 32768 units

#### Scenario: Pipeline: The thinking is left out when the answer fills the draft
- **WHEN** the draft has the reasoning `Plan` and an answer of 32768 letters `a`
- **THEN** the draft's Markdown is the answer alone

#### Scenario: Pipeline: A thought of characters written as entities stays inside the limit
- **WHEN** the latest paragraph of the reasoning is 32768 characters `&` and there is no answer
- **THEN** the draft's Markdown has at most 32768 units and ends with `…</tg-thinking>`, and every `&` in it begins
  a whole `&amp;`

### Requirement: The thinking stays above the answer
When words of the answer arrive, the draft SHALL show the thinking block first and the answer written so far after it,
in one rich draft, until the turn's outcome is sent. When the model starts thinking again and the engine's reply would
not hold the words written before, the draft SHALL show the thinking block alone again. The final message SHALL hold no
thinking.

#### Scenario: Thinking stays above the growing answer
- **GIVEN** a running core
- **WHEN** the owner sends `Is 1001 a prime number? Think it through, then explain in a few paragraphs.`
- **THEN** while the answer grows, the draft shows the thinking block above it with the latest thought, until the final
  message arrives

#### Scenario: Pipeline: The thinking block comes first, then the answer
- **WHEN** the draft has the reasoning `Plan` and the answer `Hi`
- **THEN** the rich draft's blocks are a thinking block with `Plan`, then a paragraph with `Hi`

#### Scenario: Thinking is gone from the answer
- **GIVEN** a running core
- **WHEN** the owner sends `Is 1001 a prime number? Think it through.` and the final message arrives
- **THEN** the final message holds the answer and none of the thinking

#### Scenario: Pipeline: A new thought after text shows the thinking again
- **WHEN** the Claude CLI writes a text block, then the start of a thinking block
- **THEN** the adapter reports a message with the text, then a message with only a reasoning part

### Requirement: The final message takes the draft's place
Every message a turn ends with, the answer or the `Turn failed: ` message, SHALL be sent with `sendRichMessage`, the
call the Bot API names to persist a rich draft, as the Markdown of the same text without the thinking element. The
answer SHALL be in the chat once.

#### Scenario: After the turn the chat holds the answer once
- **GIVEN** a running core
- **WHEN** the owner sends `Is 1001 a prime number? Think it through, then explain in a few paragraphs.` and the turn
  ends
- **THEN** the chat holds one message with the answer below the owner's message, and neither the draft nor its thinking
  block stays above or below it

#### Scenario: Pipeline: The final message is the rich message of the draft's answer
- **WHEN** the answer is `Here is **bold** text` and the last draft has the reasoning `Plan`
- **THEN** the final message is one `sendRichMessage` to the chat whose Markdown is `Here is **bold** text`, without
  a thinking element, and it carries no draft identifier

### Requirement: A long answer shows its first message while it is written
When the answer written so far is longer than one Telegram message, the draft SHALL show as much of it as one
message holds, cut as the messages of a final answer are cut. At the end every message of the answer SHALL be sent
as a rich message, and none before the turn has finished.

#### Scenario: Pipeline: The draft of a long answer is its first message
- **WHEN** the answer written so far would be cut into two messages
- **THEN** the draft's answer is the Markdown of the first of them

#### Scenario: A long answer streams and arrives whole
- **GIVEN** a running core
- **WHEN** the owner sends `Write a story of about 1200 words about a duck, in several paragraphs.`
- **THEN** the draft grows up to about one message and stays while the model writes on, and the final messages hold the
  whole answer

### Requirement: Drafts follow the events of the turn
The core SHALL send a draft at the start of a turn and after each report of the engine, and at no other time: no timer,
interval or keep-alive of its own. It SHALL have at most one draft call of a turn on its way; when a call returns, the
latest report that arrived meanwhile SHALL be sent, and the reports between SHALL NOT be.

#### Scenario: Pipeline: Only the latest state follows a slow draft
- **GIVEN** a draft call that has not returned
- **WHEN** the engine reports three more states and then the call returns
- **THEN** exactly one more draft call is made, with the third of those states

#### Scenario: Pipeline: The first draft is the thinking
- **WHEN** a turn starts in a channel with drafts
- **THEN** the first draft call is made before any report of the engine, with no text and no thinking

#### Scenario: Pipeline: No draft after the outcome
- **WHEN** the model call of a turn returns
- **THEN** no draft call of that turn starts afterwards

### Requirement: Drafts keep Telegram's limit
The Telegram channel SHALL NOT make more draft calls to one chat than `DUQ_TELEGRAM_DRAFTS_SHORT` within any
`DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS` seconds and `DUQ_TELEGRAM_DRAFTS_LONG` within any `DUQ_TELEGRAM_DRAFTS_LONG_SECONDS`
seconds, Telegram's published limit. A draft the limit does not allow now SHALL be skipped without a call and without
an error of the turn; the next report of the engine tries again.

#### Scenario: Pipeline: The short limit skips a draft
- **GIVEN** limits of 20 calls in 5 seconds and 40 in 30 seconds
- **WHEN** 20 drafts to one chat have been allowed within the last 5 seconds
- **THEN** the next draft to that chat is skipped, one to another chat is allowed, and one to the first chat is allowed
  once the oldest of the 20 is 5 seconds old

#### Scenario: Pipeline: The long limit skips a draft
- **GIVEN** limits of 20 calls in 5 seconds and 40 in 30 seconds
- **WHEN** 40 drafts to one chat have been allowed within the last 30 seconds, none 20 within 5
- **THEN** the next draft to that chat is skipped

### Requirement: A 429 holds the drafts of a chat
When Telegram answers a draft with `429`, the Telegram channel SHALL skip that draft, and every draft to that chat until
the `retry_after` seconds of that answer have passed, without a call and without an error of the turn, and SHALL log
the warning `telegram draft held` once, for the answer.

#### Scenario: Pipeline: A 429 holds the drafts of the chat
- **WHEN** Telegram answers a draft with `429` and `retry_after` 3
- **THEN** the draft is skipped, every draft to that chat within 3 seconds is skipped without a call, one after them
  is allowed, and the log holds one warning `telegram draft held` and no error

### Requirement: A failed turn leaves only its failure
When a turn fails after its draft has shown part of the answer, the core SHALL send `Turn failed: <cause>` as today, and
nothing of the half-written answer SHALL stay in the chat.

#### Scenario: Restart in the middle of an answer
- **GIVEN** a running core whose draft shows part of an answer
- **WHEN** the core is stopped and started again
- **THEN** the chat shows the whole answer, once, and no part of the half-written answer beside it

### Requirement: A possible silence marker is held back
The draft's answer SHALL be what the owner would be sent if the answer ended there, by the one function of
`chosen-silence` that decides the sent answer. The last line of the answer written so far SHALL be left out also
while it is no more than a beginning of `NO_REPLY`, in any letter case with only white space around it. While only
white space is left, the draft SHALL show the thinking only, no text.

#### Scenario: A silent answer shows no text
- **GIVEN** a running core
- **WHEN** the owner sends a message the model answers with `NO_REPLY`
- **THEN** the chat shows no text of an answer, in a draft or a message

#### Scenario: Pipeline: The beginning of the marker is held back
- **WHEN** the answer written so far is `NO_`, then ` no_reply `, then `NO_REPLY\nHi`, then `No, thanks`
- **THEN** the draft shows the thinking, the thinking, the text `Hi`, and the text `No, thanks`

#### Scenario: Pipeline: The draft never shows the marker
- **WHEN** the answer written so far is `NO_REPLY`, a space, a line break and `Done.`; `NO_REPLY`, a carriage
  return, a line break and `Done.`; a space, `NO_REPLY`, a line break and `Done.`; a line break, `NO_REPLY`, a line
  break and `Done.`; the lines `NO_REPLY`, `NO_REPLY` and `Done.`; `Here it is.`, a line break and `NO_`; the lines
  `One.`, `NO_REPLY` and `Two.`; `NO_REPLY.`; and `I could reply NO_REPLY here.`
- **THEN** the draft's text is `Done.` for the first five; `Here it is.`; the lines `One.` and `Two.`; and the last
  two unchanged

### Requirement: Every engine adapter reports the message as it is written
Every engine adapter SHALL, for a call with a watcher, report the model's message each time its runtime reports
progress: a reasoning part with the runtime's own text of the thinking so far once the model has started to think, and
a text part with the text so far as the reply would hold it if the call ended there, an answer that a joined message
continues included. The last report of a call that
succeeds SHALL hold the text of its reply; a call without a watcher SHALL report nothing.

#### Scenario: Engine reports the text before the reply
- **WHEN** a call with a watcher runs with the user message `Count from one to twenty in words.`
- **THEN** it reports at least two messages with text before it returns, each text a beginning of the next
- **AND** the text of its last report is the text of its reply

#### Scenario: Pipeline: The Claude stream lines become reports
- **WHEN** the Claude CLI writes the start of a thinking block, a `thinking_tokens` line, the thinking delta `Count`,
  the start of a text block and the text deltas `Hel` and `lo`
- **THEN** the adapter reports an empty reasoning, the same again, the reasoning `Count`, then the reasoning `Count`
  with the texts `Hel` and `Hello`

#### Scenario: Pipeline: The Claude CLI is asked for its thinking
- **WHEN** the adapter starts the Claude CLI
- **THEN** its arguments hold `--include-partial-messages` and `--thinking-display summarized`

#### Scenario: Pipeline: The provider's chunks become reports
- **WHEN** the provider streams a comment line, a chunk with the reasoning `Think`, a chunk with the content `Hi`, a
  chunk with the finish reason `stop`, a chunk with the usage, then `[DONE]`
- **THEN** the adapter reports the reasoning `Think`, then the reasoning with the text `Hi`, and returns the reply `Hi`
  with that usage

#### Scenario: Pipeline: A provider's stream that ends early fails the call
- **WHEN** the provider's stream ends without `[DONE]`
- **THEN** the call fails with `the model provider's stream ended early.`

#### Scenario: Pipeline: The runtime's chunks become reports
- **WHEN** the Antigravity runtime sends a thought chunk and then the message chunk `again` during a prompt, as the
  recording `lost` holds them
- **THEN** the adapter reports the reasoning of the thought chunk, then that reasoning with the text `again`

### Requirement: A draft leaves nothing in the journal
The core SHALL keep nothing of a draft: the journal of a turn shown in drafts SHALL hold the same events as the
journal of a turn in a channel without drafts, and no table holds a draft. A draft lives in the memory of the turn's
model call and ends with it.

#### Scenario: A streamed turn leaves the usual events
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner sends `hello` and the final answer arrives after its draft
- **THEN** the table `events` holds five new rows: `input.received`, `turn.started`, `model.replied`, `turn.finished`,
  `answer.delivered`

### Requirement: live-answer is built of these packages
The capability SHALL be built of `internal/agent/live.go`, the drafter of one turn; the field `Watch` of
`engine.Request`, through which every engine adapter reports the message as it is written; the port
`channel.Drafts` and its Telegram adapter, which draws a draft and keeps Telegram's limits. The ports and the
adapters are stated by their own capabilities. The application SHALL know nothing of a platform's draft.

#### Scenario: Pipeline: A channel without drafts gets the answer alone
- **GIVEN** an agent whose channel does not implement `channel.Drafts`
- **WHEN** the owner sends a message and the model answers
- **THEN** the engine's call has no watcher, and the channel is sent the answer once

### Requirement: The drafter shows the latest report, one call at a time
While a model call runs in a channel with drafts, the engine's watcher SHALL never wait for a draft; at most one
draft call SHALL be on its way, and the next one SHALL show the latest report, skipping those between. The turns
SHALL stop the drafter once, after the answer call returns and before the outcome is written. During a compaction call
its draft SHALL be `channel.Draft{Compacting: true, Thinking}`; during an answer call, `channel.Draft{Thinking, Text}`.

#### Scenario: Pipeline: A report during a slow draft does not block the engine
- **GIVEN** a draft call that has not returned
- **WHEN** the engine's watcher is called three times
- **THEN** each call returns at once, without waiting for the draft

### Requirement: What live-answer stores
The capability SHALL store nothing: no table, no row of the journal, no secret. The identifier of a turn's draft is
the `seq` of the turn's `input.received`, which the journal already holds, so that one turn has one draft and no
identifier is zero.

#### Scenario: Pipeline: The draft of a turn is named by the turn
- **GIVEN** an agent whose channel implements `channel.Drafts`
- **WHEN** the turn whose `input.received` has the `seq` 7 runs
- **THEN** every draft call of that turn carries the identifier 7 and the address of the turn's input

### Requirement: The configuration of live-answer
`internal/agent` SHALL read no variable for a draft and SHALL hold no timer, interval or limit of one. The Telegram
adapter reads `DUQ_TELEGRAM_DRAFTS_SHORT`, `DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS`, `DUQ_TELEGRAM_DRAFTS_LONG` and
`DUQ_TELEGRAM_DRAFTS_LONG_SECONDS`, each an `environment.Positive`, refused by `internal/environment` when absent,
empty, not a number or not above zero. None has a default in code.

#### Scenario: Pipeline: A draft limit of zero stops the core
- **WHEN** the core is started with `DUQ_TELEGRAM_DRAFTS_SHORT` set to `0`
- **THEN** it exits with code 1 and standard error contains `DUQ_TELEGRAM_DRAFTS_SHORT`

### Requirement: A draft shows finished blocks as formatting and the block being written as its characters
The answer in a draft SHALL be the finished blocks, those before the last empty line outside a fenced block that has a
line after it, as the Markdown of the final message, then the block being written as its characters: each of
``\`~*_=|$[]<&#>+-.)`` escaped by a backslash, every other as it is, no line indented. The owner SHALL read no
backslash the model did not write. No construct has a rule of its own; nothing unfinished SHALL reach Telegram's
parser. The final message SHALL be unchanged.

#### Scenario: Formatting appears when its block is finished
- **GIVEN** a running core
- **WHEN** the owner sends `Write four paragraphs about ducks, each beginning with two words in bold.`
- **THEN** before the final message arrives a draft shows the first words of a finished paragraph bold, and the final
  message shows the first words of every paragraph bold, with no `*`

#### Scenario: A list and a code block are written without a failed turn
- **GIVEN** a running core with the engine `native`
- **WHEN** the owner sends
  `Give me a numbered list of 15 fruits, each name in bold followed by two sentences about it.` three times, and
  then `Reply with only a Python code block that prints the numbers from 1 to 20, one per line.` three times
- **THEN** no turn fails, the draft of each grows while it is written, each final message is the numbered list with
  its names bold or the code block, and the core's log holds no `telegram draft not shown`

#### Scenario: A paragraph being written shows no backslash
- **GIVEN** a running core
- **WHEN** the owner sends `Write a story of about 300 words about a duck, with many commas, colons and semicolons.`
- **THEN** no draft shows a backslash, and the final message shows none

#### Scenario: Pipeline: The block being written is shown as its characters
- **WHEN** the answer written so far is `Here is **bold`
- **THEN** the draft's Markdown is `Here is \*\*bold`

#### Scenario: Pipeline: A finished block is shown as its Markdown
- **WHEN** the answer written so far is `It is **bold**.`, an empty line, and `` And `co ``
- **THEN** the draft's Markdown is `It is **bold**.`, an empty line, and ``And \`co``

#### Scenario: Pipeline: A draft that names a price shows the price
- **WHEN** the answer written so far is `It costs $5`
- **THEN** the draft's Markdown is `It costs \$5`

#### Scenario: Pipeline: A character that writes no mark is shown as it is
- **WHEN** the answer written so far is `Well, "it's" 50% {a/b}; ok? @me ^ go: (now!`
- **THEN** the draft's Markdown is that text unchanged

#### Scenario: Pipeline: No prefix of an answer drafts an unfinished construct
- **WHEN** every prefix of answers that hold numbered, bulleted and task lists, emphasis of every kind, formulas, a
  spoiler, a code span, a link, headings, a rule, a quotation, a fenced code block with an empty line inside, a
  table, a tag of HTML and a footnote is drafted
- **THEN** each draft is whole blocks of the final message, no code block among them left open, followed by text in
  which every character that writes a mark has a backslash before it

#### Scenario: Pipeline: A draft with a block being written fits in one message
- **WHEN** the answer written so far is 32768 characters `*`
- **THEN** the draft's Markdown has at most 32768 units

### Requirement: A draft that is not shown changes nothing of the turn
A draft the platform does not show SHALL NOT fail the turn, end the engine's call or change its answer, whatever the
reason. The Telegram channel SHALL log a draft that Telegram refuses other than with `429`, that cannot reach
Telegram or whose address is no chat as the error `telegram draft not shown` with the cause and without the token,
and SHALL log nothing of a draft cut short because its caller ended it.

#### Scenario: Pipeline: A draft Telegram refuses is logged, and the answer is sent
- **GIVEN** a Telegram channel whose `sendRichMessageDraft` is refused with `400` and the description
  `Bad Request: RICH_MESSAGE_EMPTY`
- **WHEN** `Draft` is called and then `Send`
- **THEN** the log holds one error `telegram draft not shown` with that description, and `Send` posts
  `sendRichMessage` and returns no error

#### Scenario: Pipeline: A draft cut short by the end of its call is not logged
- **GIVEN** a Telegram channel whose transport answers no request until its context ends
- **WHEN** `Draft` is called in a context that was cancelled
- **THEN** the log holds nothing

### Requirement: The drafter and the text of a draft use the standard library
The drafter SHALL use the standard library only: `context.WithCancel` gives it a context of its own, which the turn
ends once the model call has returned, and `sync/atomic` keeps the latest report; it is written by hand, since no
maintained library shows the latest value, one call at a time, by events alone. The Telegram adapter SHALL escape
the block being written with `regexp`: a draft needs no parser of Markdown.

#### Scenario: Pipeline: A draft on its way ends when the model call returns
- **GIVEN** a channel whose draft call returns only when its context ends
- **WHEN** the turn of the owner's message runs and the engine returns the answer `ok`
- **THEN** the draft call has returned, and the owner is sent `ok`

### Requirement: A compaction shows the compact Zen Duq video sticker and a two-line compacting caption
While a turn compacts earlier history, the Telegram channel SHALL post `compaction.webm` via `sendSticker` once per compacting draft (reusing `file_id` and deleting it when compaction or the draft context ends) and stream deduplicated two-line rich drafts: `<tg-thinking>Compacting context</tg-thinking>` followed by a plain-text paragraph (`Читаю историю…` or the latest completed heading trimmed on a word boundary up to 36 runes).

#### Scenario: Owner sees the compact Zen Duq sticker and aligned two-line compacting caption
- **GIVEN** a running core whose context reaches the engine's request limit with the owner's next message
- **WHEN** the owner sends a message in Telegram and the turn compacts and answers
- **THEN** while compaction runs the chat shows the compact `512×224` Zen Cyber-Duck sticker above a two-line bubble (`Compacting context` shimmering on line 1 and the current section heading on line 2 beside the timestamp, with no empty bottom line), and once compaction ends the sticker is deleted and only the final answer remains

#### Scenario: Pipeline: Compaction turns stream summary progress and transition cleanly to the answer
- **GIVEN** an agent on a channel with drafts whose context reaches the limit with the owner's next message
- **WHEN** the owner sends a message, the summarising call reports reasoning and then summary lines, and the answer call reports and returns the answer
- **THEN** every draft call of the turn carries the turn's draft identifier: first a compacting draft before the summarising call reports, then compacting drafts holding the summary text only (no internal reasoning and no answer text), then an empty non-compacting draft as soon as compaction ends, then the answer draft, and finally `Send`

#### Scenario: Pipeline: The compaction draft posts the Zen Duq video sticker and aligns a two-line compacting caption
- **WHEN** a compacting draft starts empty, streams every prefix of a multi-section Markdown summary with parenthetical subtitles, long headings, and bullet lists, and transitions to a non-compacting draft or canceled context
- **THEN** the Telegram channel posts one silent `compaction.webm` `sendSticker` per compaction (reusing `file_id` on subsequent compactions), deletes it when compaction or the draft context ends, ignores bullet lines and unchanged prefixes, and sends `<tg-thinking>Compacting context</tg-thinking>\n\n<plain line>` with headings trimmed cleanly on word boundaries

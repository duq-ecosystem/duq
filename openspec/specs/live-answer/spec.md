# live-answer Specification

## Purpose

The owner sees Duq's answer in the private chat while the model writes it, the model's latest thought in Telegram's
thinking block above it, and then the final message, a rich message that takes the draft's place; every engine adapter reports a call's message as it is written.

## Requirements

### Requirement: The answer appears as it is written
In a private chat, from the start of a turn until its outcome is sent, the core SHALL show the owner a Telegram draft
of the turn, with one draft identifier, not zero, for the whole turn. Once the model has written words of the answer,
the draft SHALL show the answer written so far with `sendRichMessageDraft` and SHALL grow as the model writes. No draft
SHALL remain in the chat after the final message.

#### Scenario: Owner sees the answer grow
- **GIVEN** a running core
- **WHEN** the owner sends `Write a story of about 300 words about a duck.`
- **THEN** before the final message arrives, the chat shows a draft whose text grows at least twice while the model
  writes
- **AND** the final message is the answer the journal's `model.replied` of that turn holds, and no draft remains in the
  chat

#### Scenario: Every engine streams
- **GIVEN** a running core with the engine `claude`, then `antigravity`, then `native`
- **WHEN** the owner sends `Write a story of about 300 words about a duck.` on each
- **THEN** each time the chat shows a draft whose text grows before the final message arrives

#### Scenario: The greeting of a version streams
- **GIVEN** a core on a version the owner has not been greeted on
- **WHEN** the core starts
- **THEN** the greeting appears in the owner's chat as a growing draft before its final message

### Requirement: The thinking is shown in Telegram's thinking block
While the draft has neither words of reasoning nor anything of the answer to show, it SHALL be `sendMessageDraft` with an
empty text, Telegram's "Thinking…" placeholder. Once the model has written words of reasoning, the draft SHALL be
`sendRichMessageDraft` whose first block is one `InputRichBlockThinking` holding the latest paragraph of the reasoning
in full.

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
- **WHEN** the reasoning so far is `First step.\n\nSecond, a much longer step of 300 characters…` and no answer
- **THEN** the thinking block's text is the whole second paragraph

### Requirement: The thinking is cut only at Telegram's limit
The thinking block's paragraph SHALL be cut only where the rich draft would exceed Telegram's published limit of 32768
characters of a rich message's text, counted as the thinking block's text and the text of the answer's first message:
then to the characters that fit, `…` the last of them. When the answer's first message leaves no character, the draft
SHALL be the answer alone.

#### Scenario: Pipeline: The thinking is cut only at Telegram's limit
- **WHEN** the latest paragraph of the reasoning and the draft's answer together have more than 32768 characters
- **THEN** the thinking block holds the paragraph's first characters, `…` the last of them, so that its text and the
  text of the answer's first message have 32768 characters together

#### Scenario: Pipeline: The thinking is left out when the answer fills the draft
- **WHEN** the draft has the reasoning `Plan` and an answer of 32768 letters `a`
- **THEN** the rich draft is the answer's blocks alone, without a thinking block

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

### Requirement: The live answer looks like the final message
The answer in a draft SHALL be made from the text and entities of the final message as it would be formatted and split
if the answer ended at that point, each entity becoming its rich form and every other character plain rich text. A
formatting mark the model has opened but not yet closed SHALL NOT make a draft fail.

#### Scenario: Formatting is shown while it is written
- **GIVEN** a running core
- **WHEN** the owner sends `Give me a short list of three fruits in bold.`
- **THEN** the draft shows the finished items bold before the final message arrives, and the final message shows them
  the same way

#### Scenario: Pipeline: An unclosed mark is drawn as text
- **WHEN** the answer written so far is `Here is **bold`
- **THEN** the draft's answer is one paragraph of the plain text `Here is **bold`, and for `Here is **bold** text` it
  is the plain `Here is `, the bold `bold` and the plain ` text`

#### Scenario: Pipeline: Every mark of the final message has its rich form
- **WHEN** the answer written so far has a heading, bold, italic, strikethrough, code, a web link, a link that is not a
  web address, a bullet list, a task list, a quotation, a fenced code block with a language, a table and a thematic
  break
- **THEN** each part of the draft's answer is the rich form of the final message's text and entity over it: bold,
  italic, strikethrough, code and a link the rich text of the same kind, a pre-formatted entity a pre-formatted block
  with its language, a quotation a quotation block, and the rest plain text in paragraphs between those blocks

### Requirement: The final message takes the draft's place
Every message a turn ends with, the answer or the `Turn failed: ` message, SHALL be sent with `sendRichMessage`, the
call the Bot API names to persist a rich draft, as the blocks the draft makes of the same text without the thinking
block. The answer SHALL be in the chat once.

#### Scenario: After the turn the chat holds the answer once
- **GIVEN** a running core
- **WHEN** the owner sends `Is 1001 a prime number? Think it through, then explain in a few paragraphs.` and the turn
  ends
- **THEN** the chat holds one message with the answer below the owner's message, and neither the draft nor its thinking
  block stays above or below it

#### Scenario: Pipeline: The final message is the rich message of the draft's answer
- **WHEN** the answer is `Here is **bold** text` and the last draft has the reasoning `Plan`
- **THEN** the final message is one `sendRichMessage` to the chat whose blocks are the draft's blocks after its thinking
  block, and it carries no draft identifier

### Requirement: A long answer shows its first message while it is written
When the answer written so far is longer than one Telegram message, the draft SHALL show the first message of the final
answer as it would be split if the answer ended at that point. At the end every message of the answer SHALL be sent as
a rich message, and none before the turn has finished.

#### Scenario: Pipeline: The draft of a long answer is its first message
- **WHEN** the answer written so far would be split into two messages
- **THEN** the draft's answer is made from the text and entities of the first of them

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
the `retry_after` seconds of that answer have passed, without a call and without an error of the turn.

#### Scenario: Pipeline: A 429 holds the drafts of the chat
- **WHEN** Telegram answers a draft with `429` and `retry_after` 3
- **THEN** the draft is skipped, every draft to that chat within 3 seconds is skipped without a call, and one after them
  is allowed

### Requirement: A failed draft fails the turn
A draft call that Telegram refuses other than with `429`, or that cannot reach Telegram, SHALL end the engine's call and
fail the turn with the cause `the live answer could not be shown: <error>`, recorded in its `turn.finished` and sent as
`Turn failed: <cause>`. The core SHALL go on with the next turn.

#### Scenario: Pipeline: A refused draft fails the turn
- **GIVEN** a turn whose draft call fails with the error E
- **WHEN** the turn ends
- **THEN** its failure is `the live answer could not be shown: E`, whatever the engine's call returned

### Requirement: A failed turn leaves only its failure
When a turn fails after its draft has shown part of the answer, the core SHALL send `Turn failed: <cause>` as today, and
nothing of the half-written answer SHALL stay in the chat.

#### Scenario: Restart in the middle of an answer
- **GIVEN** a running core whose draft shows part of an answer
- **WHEN** the core is stopped and started again
- **THEN** the chat shows the whole answer, once, and no part of the half-written answer beside it

### Requirement: A possible silence marker is held back
While the answer written so far, without the white space before it and in any letter case, is empty, a beginning of
`NO_REPLY` or `NO_REPLY` with white space after it, the draft SHALL show the thinking only, no text. Otherwise the
draft's answer SHALL be the text the owner would be sent if the answer ended there, without its marker line.

#### Scenario: A silent answer shows no text
- **GIVEN** a running core
- **WHEN** the owner sends a message the model answers with `NO_REPLY`
- **THEN** the chat shows no text of an answer, in a draft or a message

#### Scenario: Pipeline: The beginning of the marker is held back
- **WHEN** the answer written so far is `NO_`, then ` no_reply `, then `NO_REPLY\nHi`, then `No, thanks`
- **THEN** the draft shows the thinking, the thinking, the text `Hi`, and the text `No, thanks`

### Requirement: Nothing of a draft is stored
The core SHALL keep nothing of a draft: the journal of a turn SHALL hold the same events as the journal of a turn
without drafts, and the bus SHALL carry no message of a draft.

#### Scenario: A streamed turn leaves the usual events
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner sends `hello` and the final answer arrives after its draft
- **THEN** the table `events` holds five new rows: `input.received`, `turn.started`, `model.replied`, `turn.finished`,
  `answer.delivered`

### Requirement: Every engine adapter reports the message as it is written
Every engine adapter SHALL, for a call with a watcher, report the model's message each time its runtime reports
progress: a reasoning part with the runtime's own text of the thinking so far once the model has started to think, and
a text part with the text so far as the reply would hold it if the call ended there. The last report of a call that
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
- **WHEN** the Antigravity runtime sends a thought chunk `Plan`, then message chunks `Hel` and `lo` during a prompt
- **THEN** the adapter reports the reasoning `Plan`, then the reasoning with the texts `Hel` and `Hello`

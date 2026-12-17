## Purpose

The owner sees Duq's answer in the private chat while the model writes it, preceded by one short line of the model's
thinking, and then the final message as before; every engine adapter reports a call's message as it is written.

## ADDED Requirements

### Requirement: The answer appears as it is written
In a private chat, from the start of a turn until its outcome is sent, the core SHALL show the owner a draft of the
answer with Telegram's `sendRichMessageDraft`, using one draft identifier, not zero, for the whole turn. The draft SHALL
show the answer written so far and SHALL grow as the model writes. The final message SHALL then be sent as the answer
is sent today, and the draft SHALL be gone from the chat after it.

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

### Requirement: Thinking is shown in one short line
From the start of a turn until the first words of the answer, the draft SHALL show Telegram's thinking block. When the
engine has reported reasoning, the block SHALL hold its latest non-empty line, cut to `DUQ_TELEGRAM_THINKING_LENGTH`
characters with `…` as the last of them; otherwise the block SHALL hold no text of the reasoning.

#### Scenario: Thinking block before the answer
- **GIVEN** a running core
- **WHEN** the owner sends a message
- **THEN** the chat shows Telegram's thinking block before any words of the answer

#### Scenario: Thinking line follows the reasoning
- **GIVEN** a running core whose engine reports the words of the model's reasoning
- **WHEN** the owner sends `Is 1001 a prime number? Think it through.`
- **THEN** the thinking block shows one line of the model's reasoning, never longer than `DUQ_TELEGRAM_THINKING_LENGTH`
  characters, and the line changes as the reasoning goes on

#### Scenario: Pipeline: A thinking line is the last line, cut
- **WHEN** the reasoning written so far is `First step.\nSecond, a much longer step` and the length is 10
- **THEN** the thinking line is `Second, a…`

### Requirement: The thinking gives way to the answer
When the first words of the answer arrive, the draft SHALL show the answer in place of the thinking block. When the
model starts thinking again after words of the answer and the engine's reply would not hold those words, the draft
SHALL show the thinking block again. The final message SHALL hold no thinking.

#### Scenario: Thinking is gone from the answer
- **GIVEN** a running core
- **WHEN** the owner sends `Is 1001 a prime number? Think it through.` and the final message arrives
- **THEN** the final message holds the answer and none of the thinking

#### Scenario: Pipeline: A new thought after text shows the thinking again
- **WHEN** the engine reports a message with a text part, then a message with only a reasoning part
- **THEN** the draft shows the answer, then the thinking block

### Requirement: The live answer looks like the final message
The text of a draft SHALL be formatted exactly as the final message would be if the answer ended at that point. A
formatting mark the model has opened but not yet closed SHALL NOT make a draft fail.

#### Scenario: Formatting is shown while it is written
- **GIVEN** a running core
- **WHEN** the owner sends `Give me a short list of three fruits in bold.`
- **THEN** the draft shows the finished items bold before the final message arrives, and the final message shows them
  the same way

#### Scenario: Pipeline: An unclosed mark is drawn
- **WHEN** the answer written so far is `Here is **bold`
- **THEN** the draft is drawn without an error, and the answer `Here is **bold** text` is drawn as the final message is

### Requirement: A long answer streams the message being written
When the answer written so far is longer than one Telegram message, the draft SHALL show only what the last message of
the final answer would hold if the answer ended at that point. At the end every message of the answer SHALL be sent as
today.

#### Scenario: Pipeline: The draft of a long answer is its last message
- **WHEN** the answer written so far would be split into two messages
- **THEN** the draft's text is the second of them

### Requirement: A draft stays while the model thinks
While a turn runs, the core SHALL send the current draft again whenever no draft has been sent for
`DUQ_TELEGRAM_DRAFT_REFRESH` seconds, so that it does not expire. It SHALL stop when the turn's outcome is sent.

#### Scenario: Long thinking keeps its draft
- **GIVEN** a running core with the engine `claude`
- **WHEN** the owner sends a message the model thinks about for longer than 30 seconds before it answers
- **THEN** the thinking block stays in the chat until the answer starts

#### Scenario: Pipeline: The draft is sent again after the pause and stops with the outcome
- **GIVEN** a draft sent at the time T on a fake clock
- **WHEN** the clock reaches T plus the refresh, and later the outcome of the turn is sent
- **THEN** the same draft is sent once more at T plus the refresh, and never after the outcome

### Requirement: Drafts follow Telegram's pace
The core SHALL have at most one draft call of a turn on its way. When a draft call returns and the answer has changed
since, the core SHALL send the latest state at once; states between SHALL NOT be sent. When Telegram answers a draft
with `429`, the core SHALL wait the `retry_after` seconds of that answer and then send the latest state.

#### Scenario: Pipeline: Only the latest state follows a slow draft
- **GIVEN** a draft call that has not returned
- **WHEN** the engine reports three more states and then the call returns
- **THEN** exactly one more draft call is made, with the third of those states

#### Scenario: Pipeline: A draft answered with 429 waits the time Telegram names
- **WHEN** a draft call is answered with `429` and `retry_after` 3, on a fake clock
- **THEN** no draft call is made before 3 seconds have passed, and then one with the latest state

### Requirement: A failed draft fails the turn
A draft call that fails other than with `429` SHALL end the engine's call and fail the turn with the cause
`the live answer could not be shown: <error>`, recorded in its `turn.finished`. The core SHALL go on with the next turn.

#### Scenario: Pipeline: A refused draft fails the turn
- **GIVEN** a turn whose draft call fails with the error E
- **WHEN** the turn ends
- **THEN** its `turn.finished` holds the error `the live answer could not be shown: E`, the journal holds no
  `model.replied` of it, and the next input starts a turn

### Requirement: A failed turn replaces the live answer
When a turn fails after its draft has shown part of the answer, the core SHALL send `Turn failed: <cause>` as today, and
nothing of the half-written answer SHALL stay in the chat.

#### Scenario: Restart in the middle of an answer
- **GIVEN** a running core whose draft shows part of an answer
- **WHEN** the core is stopped and started again
- **THEN** the chat shows `Turn failed: the core restarted.` and no part of the half-written answer

### Requirement: Nothing of a draft is stored
The core SHALL keep nothing of a draft: the journal of a streamed turn SHALL hold the same events as the journal of a
turn today, and the bus SHALL carry no message of a draft.

#### Scenario: A streamed turn leaves the usual events
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner sends `hello` and the final answer arrives after its draft
- **THEN** the table `events` holds five new rows: `input.received`, `turn.started`, `model.replied`, `turn.finished`,
  `answer.delivered`

### Requirement: Every engine adapter reports the message as it is written
Every engine adapter SHALL, for a call that asks for it, report the model's message each time the runtime has written
more of it: the reasoning so far, and the text so far as the call's reply would hold it if the call ended there. The
last report of a call that succeeds SHALL hold the text of its reply. A call that does not ask SHALL report nothing.

#### Scenario: Engine reports the text before the reply
- **WHEN** a call that asks for reports runs with the user message `Count from one to twenty in words.`
- **THEN** it reports at least two messages with text before it returns, each text a beginning of the next
- **AND** the text of its last report is the text of its reply

#### Scenario: Pipeline: The Claude stream lines become reports
- **WHEN** the Claude CLI writes a `stream_event` of a thinking block, then of the text deltas `Hel` and `lo`
- **THEN** the adapter reports a message with an empty reasoning part, then the texts `Hel` and `Hello`

#### Scenario: Pipeline: The provider's chunks become reports
- **WHEN** the provider streams chunks with the reasoning `Think` and then the content `Hi`, a finish reason `stop`
  and usage, then `[DONE]`
- **THEN** the adapter reports the reasoning `Think`, then the text `Hi`, and returns the reply `Hi` with that usage

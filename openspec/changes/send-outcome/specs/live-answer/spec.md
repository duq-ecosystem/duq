## ADDED Requirements

### Requirement: A draft shows finished blocks as formatting and the block being written as its characters
The answer in a draft SHALL be the blocks the model has finished, those before the last empty line that is outside a
fenced code block and has a line after it, as the Markdown the final message will hold, then the block being written
as its characters: every character of ASCII punctuation escaped by a backslash, no line indented. No construct of
Markdown has a rule of its own in a draft, and nothing the model has not finished SHALL reach Telegram's parser.
The final message SHALL be unchanged.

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

#### Scenario: Pipeline: The block being written is shown as its characters
- **WHEN** the answer written so far is `Here is **bold`
- **THEN** the draft's Markdown is `Here is \*\*bold`

#### Scenario: Pipeline: A finished block is shown as its Markdown
- **WHEN** the answer written so far is `It is **bold**.`, an empty line, and `` And `co ``
- **THEN** the draft's Markdown is `It is **bold**.`, an empty line, and ``And \`co``

#### Scenario: Pipeline: A draft that names a price shows the price
- **WHEN** the answer written so far is `It costs $5`
- **THEN** the draft's Markdown is `It costs \$5`

#### Scenario: Pipeline: No prefix of an answer drafts an unfinished construct
- **WHEN** every prefix of answers that hold numbered, bulleted and task lists, emphasis of every kind, formulas, a
  spoiler, a code span, a link, headings, a rule, a quotation, a fenced code block with an empty line inside, a
  table, a tag of HTML and a footnote is drafted
- **THEN** each draft is whole blocks of the final message, no code block among them left open, followed by text in
  which every character of ASCII punctuation has a backslash before it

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

## MODIFIED Requirements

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

### Requirement: A 429 holds the drafts of a chat
When Telegram answers a draft with `429`, the Telegram channel SHALL skip that draft, and every draft to that chat until
the `retry_after` seconds of that answer have passed, without a call and without an error of the turn, and SHALL log
the warning `telegram draft held` once, for the answer.

#### Scenario: Pipeline: A 429 holds the drafts of the chat
- **WHEN** Telegram answers a draft with `429` and `retry_after` 3
- **THEN** the draft is skipped, every draft to that chat within 3 seconds is skipped without a call, one after them
  is allowed, and the log holds one warning `telegram draft held` and no error

## REMOVED Requirements

### Requirement: A draft shows the answer as the final message will
**Reason**: The requirement had the adapter draw an unfinished Markdown document as a finished one, by guessing and
closing the marks the model had opened. The guess was a model of Telegram's parser written by hand, and it was
repaired once for each construct production found.
**Migration**: `A draft shows finished blocks as formatting and the block being written as its characters`. The
owner reads the marks of the block being written as characters until it is finished; the final message is the same.

### Requirement: A draft shows no block that has only its marker
**Reason**: It was one more rule of the same guess, for a line that only opens a block. The block being written is
shown as characters, so no opener reaches Telegram's parser.
**Migration**: `A draft shows finished blocks as formatting and the block being written as its characters`; its
scenario `A list and a code block are written without a failed turn` takes the place of `A long list is shown while
it is written` and `An answer that begins with a code block is shown while it is written`.

### Requirement: A failed draft fails the turn
**Reason**: A draft is a convenience. A draft that failed cost the owner the whole answer, which the model had
written or was writing, and every construct the adapter drew wrongly became a failed turn.
**Migration**: `A draft that is not shown changes nothing of the turn`. The failure `the live answer could not be
shown: <error>` no longer exists; the cause is the error `telegram draft not shown` of the core's log.

### Requirement: A failed draft ends the model call by its cause
**Reason**: It was the mechanism of `A failed draft fails the turn`: a draft cancelled the model call with
`draftError` as the cause. `Drafts.Draft` returns nothing, and `channel.ErrDraftLater` is gone with its one reader.
**Migration**: `The port Drafts` of `channel-choice`; a draft the platform's limits hold is skipped inside the
adapter, as `Drafts keep Telegram's limit` and `A 429 holds the drafts of a chat` state.

### Requirement: The libraries of live-answer
**Reason**: It named `context.WithCancelCause` as what carries a failed draft to the model call, and its scenario
was that failure. No draft ends a model call any more.
**Migration**: `The drafter and the text of a draft use the standard library`.

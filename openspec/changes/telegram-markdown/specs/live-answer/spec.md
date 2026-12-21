## MODIFIED Requirements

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
The thinking's paragraph SHALL be cut only where the draft would exceed Telegram's published limit of 32768
characters of a rich message's text, counted as the paragraph and the Markdown of the answer's first message: then to
the characters that fit, `…` the last of them. When the answer's first message leaves no character, the draft SHALL
be the answer alone.

#### Scenario: Pipeline: The thinking is cut only at Telegram's limit
- **WHEN** the latest paragraph of the reasoning and the draft's answer together have more than 32768 characters
- **THEN** the thinking element holds the paragraph's first characters, `…` the last of them, so that they and the
  answer's first message have 32768 characters together

#### Scenario: Pipeline: The thinking is left out when the answer fills the draft
- **WHEN** the draft has the reasoning `Plan` and an answer of 32768 letters `a`
- **THEN** the draft's Markdown is the answer alone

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
- **THEN** the final message is one `sendRichMessage` to the chat whose Markdown is the draft's Markdown after its
  thinking element, and it carries no draft identifier

### Requirement: A long answer shows its first message while it is written
When the answer written so far is longer than one Telegram message, the draft SHALL show the first message of the final
answer as it would be cut if the answer ended at that point. At the end every message of the answer SHALL be sent as
a rich message, and none before the turn has finished.

#### Scenario: Pipeline: The draft of a long answer is its first message
- **WHEN** the answer written so far would be cut into two messages
- **THEN** the draft's answer is the Markdown of the first of them

#### Scenario: A long answer streams and arrives whole
- **GIVEN** a running core
- **WHEN** the owner sends `Write a story of about 1200 words about a duck, in several paragraphs.`
- **THEN** the draft grows up to about one message and stays while the model writes on, and the final messages hold the
  whole answer

## ADDED Requirements

### Requirement: A draft shows the answer as the final message will
The answer in a draft SHALL be the Markdown of the first message of the final answer as it would be cut if the answer
ended at that point. A formatting mark the model has opened but not yet closed SHALL NOT make a draft fail.

#### Scenario: Formatting is shown while it is written
- **GIVEN** a running core
- **WHEN** the owner sends `Give me a short list of three fruits in bold.`
- **THEN** the draft shows the finished items bold before the final message arrives, and the final message shows them
  the same way

#### Scenario: A draft with an open mark is shown
- **GIVEN** a running core
- **WHEN** the owner sends `Write three long paragraphs, each one bold as a whole.`
- **THEN** the drafts grow while a paragraph's bold mark is still open, and the turn does not fail

## REMOVED Requirements

### Requirement: The live answer looks like the final message
**Reason**: Telegram renders the Markdown of a draft; Duq no longer builds the rich form of each mark.
**Migration**: the requirement `A draft shows the answer as the final message will` takes its place.

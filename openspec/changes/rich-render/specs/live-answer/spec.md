## MODIFIED Requirements

### Requirement: The live answer looks like the final message
The answer in a draft SHALL be the blocks of the final message as it would be formatted and split if the answer ended
at that point. A formatting mark the model has opened but not yet closed SHALL NOT make a draft fail.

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
- **THEN** each part of the draft's answer is the rich form of its mark: bold, italic, strikethrough, code and a link
  the rich text of the same kind, a code block a pre-formatted block with its language, a table a pre-formatted
  block, a quotation a quotation block, and the rest plain text in paragraphs between those blocks

### Requirement: A long answer shows its first message while it is written
When the answer written so far is longer than one Telegram message, the draft SHALL show the first message of the final
answer as it would be split if the answer ended at that point. At the end every message of the answer SHALL be sent as
a rich message, and none before the turn has finished.

#### Scenario: Pipeline: The draft of a long answer is its first message
- **WHEN** the answer written so far would be split into two messages
- **THEN** the draft's answer is the blocks of the first of them

#### Scenario: A long answer streams and arrives whole
- **GIVEN** a running core
- **WHEN** the owner sends `Write a story of about 1200 words about a duck, in several paragraphs.`
- **THEN** the draft grows up to about one message and stays while the model writes on, and the final messages hold the
  whole answer

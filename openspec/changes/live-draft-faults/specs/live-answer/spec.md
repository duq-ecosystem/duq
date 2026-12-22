## ADDED Requirements

### Requirement: A draft shows no block that has only its marker
While the last line of the answer written so far, outside a fenced code block, holds only block openers of
Telegram's rich Markdown and white space, the Telegram channel SHALL leave that line out of the draft, again while
the new last line is such a line, as it leaves out a formatting mark that ends the answer. The draft SHALL show the
rest: with nothing left, the thinking alone, or the "Thinking…" placeholder. The final message SHALL be unchanged.

#### Scenario: A long list is shown while it is written
- **GIVEN** a running core with the engine `native`
- **WHEN** the owner sends
  `Give me a numbered list of 15 fruits, each name in bold followed by two sentences about it.`
  three times
- **THEN** no turn fails, a draft shows items of the list with their names bold before each final message arrives,
  and each final message is the numbered list of 15 fruits with their names bold

#### Scenario: An answer that begins with a code block is shown while it is written
- **GIVEN** a running core with the engine `native`
- **WHEN** the owner sends `Reply with only a Python code block that prints the numbers from 1 to 20, one per line.`
  three times
- **THEN** no turn fails, and each final message is the code block

#### Scenario: Pipeline: A list item that has only its marker is left out of the draft
- **WHEN** the answer written so far is `1. **Apple**\n2. **`
- **THEN** the draft's answer is `1. **Apple**`

#### Scenario: Pipeline: A draft of a marker alone is the thinking
- **WHEN** the draft has the reasoning `Plan` and the answer `- `, then no reasoning and the answer `1.`
- **THEN** the first draft's Markdown is `<tg-thinking>Plan</tg-thinking>`, and the second is the "Thinking…"
  placeholder

#### Scenario: Pipeline: No prefix of an answer drafts a block of only its openers
- **WHEN** every prefix of a numbered list in bold, a bulleted list, a task list, headings, a quotation, a fenced
  code block and nested lists and quotations is drafted
- **THEN** no draft ends with a line, outside a fenced code block, made only of block openers

## MODIFIED Requirements

### Requirement: A draft shows the answer as the final message will
The answer in a draft SHALL be the Markdown of the first message of the final answer as it would be cut if the answer
ended at that point. A formatting mark the model has opened but not yet closed SHALL NOT make a draft fail. A single
`$`, like a single `*` or `_`, is no mark: it is also the sign of a price, and a draft SHALL add none.

#### Scenario: Formatting is shown while it is written
- **GIVEN** a running core
- **WHEN** the owner sends
  `Give me a numbered list of 15 fruits, each name in bold followed by two sentences about it.`
- **THEN** a draft shows the names of the finished items bold before the final message arrives, and the final
  message shows them the same way

#### Scenario: A draft with an open mark is shown
- **GIVEN** a running core
- **WHEN** the owner sends `Write three long paragraphs, each one bold as a whole.`
- **THEN** the drafts grow while a paragraph's bold mark is still open, and the turn does not fail

#### Scenario: Pipeline: A draft that names a price gains no dollar sign
- **WHEN** the answer written so far is `It costs $5`
- **THEN** the draft's Markdown is `It costs $5`

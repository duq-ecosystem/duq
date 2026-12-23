## MODIFIED Requirements

### Requirement: A draft shows finished blocks as formatting and the block being written as its characters
The answer in a draft SHALL be the blocks the model has finished, those before the last empty line that is outside a
fenced code block and has a line after it, as the Markdown the final message will hold, then the block being written
as its characters: every character that writes a mark of Telegram's rich Markdown, one of
`` \ ` ~ * _ = | $ [ ] < & # > + - . ) ``, escaped by a backslash, every other character as it is, and no line
indented. The owner SHALL read no backslash the model did not write. No construct of Markdown has a rule of its own
in a draft, and nothing the model has not finished SHALL reach Telegram's parser. The final message SHALL be
unchanged.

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

## MODIFIED Requirements

### Requirement: Formatting reaches Telegram as formatting
Every text Duq sends to Telegram (an answer, a greeting, a `Turn failed: ` message, a fixed reply) SHALL be sent with
`sendRichMessage` as the `markdown` of the rich message, unchanged, so that Telegram renders it. The characters that
write a mark SHALL NOT appear in the message.

#### Scenario: The greeting's bold item shows no asterisks
- **WHEN** Duq's answer is `- **Talk to me in Telegram**: write in plain text and I answer.`
- **THEN** the owner reads a list item `Talk to me in Telegram: write in plain text and I answer.` with
  `Talk to me in Telegram` bold, and the message holds no `*`

#### Scenario: Pipeline: A text is sent as its Markdown
- **WHEN** the channel sends `Here is **bold** text`
- **THEN** it posts one `sendRichMessage` whose rich message has the `markdown` `Here is **bold** text` and no blocks

## ADDED Requirements

### Requirement: Telegram draws the blocks of an answer
A heading, a list, a table, a thematic break and a link of an answer SHALL be shown as Telegram draws them from the
Markdown.

#### Scenario: A table is shown as a table
- **WHEN** the owner asks for a small table of two columns
- **THEN** the owner sees a table with its rows and columns, and no `|`

#### Scenario: A heading and a list are shown as such
- **WHEN** the owner asks for a heading followed by a nested list
- **THEN** the owner sees a heading without `#` and the list with its inner items indented

## REMOVED Requirements

### Requirement: Headings are bold lines
**Reason**: Telegram renders the Markdown; a heading is Telegram's heading.
**Migration**: none; the look changes.

### Requirement: Lists are lines under bullets and numbers
**Reason**: Telegram renders the Markdown; a list is Telegram's list.
**Migration**: none; the look changes.

### Requirement: Tables are aligned columns
**Reason**: Telegram renders the Markdown; a table is Telegram's table.
**Migration**: none; the look changes.

### Requirement: A thematic break is a line
**Reason**: Telegram renders the Markdown; a thematic break is Telegram's divider.
**Migration**: none; the look changes.

### Requirement: HTML is shown as written
**Reason**: Telegram's Markdown interprets the HTML it knows.
**Migration**: none; the owner accepted it.

### Requirement: Links open their address
**Reason**: Telegram renders the links of the Markdown.
**Migration**: none; a link without a web address is shown as Telegram shows it.

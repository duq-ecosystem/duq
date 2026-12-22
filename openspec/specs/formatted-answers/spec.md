# formatted-answers Specification

## Purpose

The Markdown the model writes reaches the owner in Telegram as formatting: bold, italic, code, links, lists, quotations
and tables are shown as such, and the characters that write a mark do not appear in the message.

## Requirements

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

### Requirement: Text without marks is shown as written
Text the model writes without marks SHALL appear as written, its line breaks included; a character escaped by a
backslash and an entity reference such as `&amp;` SHALL appear as the character they stand for.

#### Scenario: Lines of plain text keep their line breaks
- **WHEN** Duq's answer is the lines `first` and `second`
- **THEN** the owner reads the lines `first` and `second`, not formatted

#### Scenario: An escaped mark is shown as its character
- **WHEN** Duq's answer is `2 \* 3 &amp; 4`
- **THEN** the owner reads `2 * 3 & 4`, not formatted

### Requirement: Emphasis is shown as bold, italic and strikethrough
`**text**` and `__text__` SHALL be shown bold, `*text*` and `_text_` italic, `***text***` bold and italic, and
`~~text~~` struck through.

#### Scenario: Bold, italic and strikethrough are shown as such
- **WHEN** Duq's answer is `**bold** *italic* _also italic_ ***both*** ~~gone~~`
- **THEN** the owner reads `bold italic also italic both gone` with `bold` bold, `italic` and `also italic` italic,
  `both` bold and italic, and `gone` struck through

### Requirement: Code is shown in a monospace font
An inline code span SHALL be shown in a monospace font, its content as written, marks inside it not applied. A fenced
or indented code block SHALL be shown as a code block of its lines, with the language a fence names. A mark around
code SHALL apply to the text around the code and not to the code, as the Bot API does not let code be part of another
entity.

#### Scenario: Inline code is monospace and keeps its asterisks
- **WHEN** Duq's answer is ``Run `go test` and `**not bold**`.``
- **THEN** the owner reads `Run go test and **not bold**.` with `go test` and `**not bold**` in a monospace font

#### Scenario: A fenced code block is a code block of its language
- **WHEN** Duq's answer is a fence ```` ```go ```` with the line `fmt.Println("hi")` and a closing fence
- **THEN** the owner sees a code block `fmt.Println("hi")` marked as Go, and no backtick

#### Scenario: Bold around inline code
- **WHEN** Duq's answer is ``**see `x` now**``
- **THEN** the owner reads `see x now` with `see ` and ` now` bold and `x` in a monospace font

### Requirement: Quotations are block quotations
A block quotation SHALL be shown as a Telegram block quotation of its content, without `>`. A quotation inside a
quotation SHALL be shown as a block quotation of its own, as the Bot API does not nest them.

#### Scenario: A quotation is a block quotation
- **WHEN** Duq's answer is `> Done is better than perfect.`
- **THEN** the owner sees a block quotation `Done is better than perfect.`, and no `>`

### Requirement: Telegram draws the blocks of an answer
A heading, a list, a table, a thematic break and a link of an answer SHALL be shown as Telegram draws them from the
Markdown.

#### Scenario: A table is shown as a table
- **WHEN** the owner asks for a small table of two columns
- **THEN** the owner sees a table with its rows and columns, and no `|`

#### Scenario: A heading and a list are shown as such
- **WHEN** the owner asks for a heading followed by a nested list
- **THEN** the owner sees a heading without `#` and the list with its inner items indented

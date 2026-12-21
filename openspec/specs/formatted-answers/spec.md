# formatted-answers Specification

## Purpose

The Markdown the model writes reaches the owner in Telegram as formatting: bold, italic, code, links, lists, quotations
and tables are shown as such, and the characters that write a mark do not appear in the message.

## Requirements

### Requirement: Formatting reaches Telegram as formatting
Every text Duq sends to Telegram (an answer, a greeting, a `Turn failed: ` message, a fixed reply) SHALL be read as
Markdown (CommonMark with GitHub's tables, strikethrough, task lists and bare links) and sent with `sendRichMessage`
as blocks made from the Markdown itself: a code block and a table a pre-formatted block, a quotation a quotation
block, every other text paragraphs whose marks are the rich text of their kind. The characters that write a mark
SHALL NOT appear in the message.

#### Scenario: The greeting's bold item shows no asterisks
- **WHEN** Duq's answer is `- **Talk to me in Telegram**: write in plain text and I answer.`
- **THEN** the owner reads `• Talk to me in Telegram: write in plain text and I answer.` with `Talk to me in Telegram`
  bold, and the message holds no `*`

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

### Requirement: Links open their address
`[label](address)` and `![alternative text](address)` with an `http` or `https` address SHALL be shown as the label,
or the alternative text, that opens the address on a tap. A link with any other address SHALL be shown as
`label (address)`, not linked. A bare `http`, `https` or `www.` address and `<address>` SHALL be shown as the address
that opens it.

#### Scenario: A link is its label opening its address
- **WHEN** Duq's answer is `See [the docs](https://example.com/docs).`
- **THEN** the owner reads `See the docs.`, and a tap on `the docs` offers to open `https://example.com/docs`

#### Scenario: A link without a web address keeps its address in text
- **WHEN** Duq's answer is `Open [the notes](notes/today.md).`
- **THEN** the owner reads `Open the notes (notes/today.md).`, not linked

#### Scenario: A bare address opens
- **WHEN** Duq's answer is `Look at https://example.com now`
- **THEN** the owner reads it as written, and a tap on `https://example.com` offers to open it

### Requirement: Headings are bold lines
A heading of any level SHALL be shown as its text in bold on its own line, without `#` and without an underline of
`=` or `-`.

#### Scenario: A heading is a bold line
- **WHEN** Duq's answer is `## Plan` followed by the paragraph `First step.`
- **THEN** the owner reads `Plan`, bold, then an empty line, then `First step.`

### Requirement: Lists are lines under bullets and numbers
An item of a bulleted list SHALL be shown as a line that starts with `• `; an item of a numbered list as a line that
starts with its number and `. `, counted from the list's first number. A task item SHALL show `☐ ` for `[ ]` and
`☑ ` for `[x]` after its bullet. A list inside an item SHALL be indented by three spaces for each level. The items of
a list SHALL be on consecutive lines.

#### Scenario: Bulleted and numbered lists
- **WHEN** Duq's answer is the lines `- apples`, `- pears`, an empty line, `3. three`, `4. four`
- **THEN** the owner reads the lines `• apples`, `• pears`, an empty line, `3. three`, `4. four`

#### Scenario: A nested list is indented
- **WHEN** Duq's answer is the lines `- fruit` and `  - apples`
- **THEN** the owner reads the lines `• fruit` and `   • apples`

#### Scenario: Tasks show their boxes
- **WHEN** Duq's answer is the lines `- [ ] write` and `- [x] read`
- **THEN** the owner reads the lines `• ☐ write` and `• ☑ read`

### Requirement: Quotations are block quotations
A block quotation SHALL be shown as a Telegram block quotation of its content, without `>`. A quotation inside a
quotation SHALL be shown as a block quotation of its own, as the Bot API does not nest them.

#### Scenario: A quotation is a block quotation
- **WHEN** Duq's answer is `> Done is better than perfect.`
- **THEN** the owner sees a block quotation `Done is better than perfect.`, and no `>`

### Requirement: Tables are aligned columns
A table SHALL be shown as a code block whose lines are its rows: the cells' text, marks removed, each padded with
spaces to its column's width in characters and separated by ` | `, with no space at the end of a line; under the
header row a line of `-` joined by `-+-`.

#### Scenario: A table is a code block of aligned columns
- **WHEN** Duq's answer is the lines `| Name | Age |`, `|---|---|`, `| **Ann** | 3 |`
- **THEN** the owner sees a code block of the lines `Name | Age`, `-----+----`, `Ann  | 3`

### Requirement: A thematic break is a line
A thematic break (`---`, `***` or `___` alone on a line) SHALL be shown as the line `———`.

#### Scenario: A thematic break is a line of dashes
- **WHEN** Duq's answer is `Before`, an empty line, `---`, an empty line, `After`
- **THEN** the owner reads `Before`, an empty line, `———`, an empty line, `After`

### Requirement: HTML is shown as written
HTML in Duq's answer SHALL be shown as the characters it is written with, not interpreted.

#### Scenario: An HTML tag is shown as written
- **WHEN** Duq's answer is `Press <kbd>Enter</kbd>.`
- **THEN** the owner reads `Press <kbd>Enter</kbd>.`

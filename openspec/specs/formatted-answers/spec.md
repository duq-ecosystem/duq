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
backslash and an entity reference such as `&amp;` SHALL appear as the character they stand for. Telegram's Markdown
joins the lines of a paragraph by a space, so the adapter SHALL end every line of words outside a fenced code block
that another line of words follows with two spaces, the hard line break of GitHub Flavored Markdown, in a message
and in a draft alike.

#### Scenario: Lines of plain text keep their line breaks
- **WHEN** Duq's answer is the lines `first` and `second`
- **THEN** the owner reads the lines `first` and `second`, not formatted

#### Scenario: Pipeline: A line break inside a paragraph is sent as a hard line break
- **WHEN** the channel sends the lines `first` and `second`, then after an empty line a fenced code block of two
  lines, and drafts the same text followed by an empty line
- **THEN** the Markdown of the message and of the draft is `first`, two spaces, a line break and `second`, and the
  code block's lines are sent as they are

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

### Requirement: Telegram draws the blocks of an answer
A heading, a list, a table, a thematic break and a link of an answer SHALL be shown as Telegram draws them from the
Markdown.

#### Scenario: A table is shown as a table
- **WHEN** the owner asks for a small table of two columns
- **THEN** the owner sees a table with its rows and columns, and no `|`

#### Scenario: A heading and a list are shown as such
- **WHEN** the owner asks for a heading followed by a nested list
- **THEN** the owner sees a heading without `#` and the list with its inner items indented

### Requirement: Code is shown as code
An inline code span SHALL be shown in a monospace font, its content as written, the marks inside it not applied. A
fenced code block SHALL be shown as a code block of its lines, with the language its fence names. No backtick that
writes the span or the fence SHALL appear in the message.

#### Scenario: Inline code is monospace with its asterisks kept
- **WHEN** Duq's answer is ``Run `go test` and `**not bold**`.``
- **THEN** the owner reads `Run go test and **not bold**.` with `go test` and `**not bold**` in a monospace font

#### Scenario: A fenced block is a code block of the language its fence names
- **WHEN** Duq's answer is a fence ```` ```go ```` with the line `fmt.Println("hi")` and a closing fence
- **THEN** the owner sees a code block `fmt.Println("hi")` marked as Go, and no backtick

### Requirement: A quotation is shown as a quotation
A block quotation SHALL be shown as a Telegram block quotation of its content, without `>`.

#### Scenario: A quoted line is a block quotation without its mark
- **WHEN** Duq's answer is `> Done is better than perfect.`
- **THEN** the owner sees a block quotation `Done is better than perfect.`, and no `>`

### Requirement: formatted-answers is built of these packages
`internal/channel/telegram` SHALL be the one package of the capability: the adapter of the port `channel` for
Telegram, and the only package that calls the Bot API. It imports the standard library, `internal/channel`,
`internal/channel/adapter`, `internal/environment`, `github.com/mymmrac/telego` and
`github.com/cenkalti/backoff/v5`, and nothing else. Only `internal/channel/registry` imports it.

#### Scenario: Pipeline: The linter holds the imports of the Telegram adapter
- **WHEN** the linter runs
- **THEN** an import in `internal/channel/telegram` outside that list fails it, and so does an import of
  `internal/channel/telegram` or of `telego` in another package

### Requirement: The Telegram adapter has one duty per file
The files of `internal/channel/telegram` SHALL be: `adapter.go`, the declaration, the variables and the installer's
check of a token; `telegram.go`, the bot's client, `Check` and the Bot API's errors; `receive.go`, the long poll and
what an update becomes; `pairing.go`, the start link and its wait; `send.go`, `Send` and the one `send`; `cut.go`,
the cut of a text and the one reader of a code fence; `draft.go`, a draft and its pace; `approval.go`, a card;
`choice.go`, the choice buttons.

#### Scenario: Pipeline: Every text and every card leaves the adapter by sendRichMessage
- **GIVEN** a Telegram channel talking to a transport of the test
- **WHEN** `Send`, `SendChoices` and `SendApproval` are called
- **THEN** each posts `sendRichMessage` and no other sending method of the Bot API

### Requirement: The port Channel carries Markdown to Telegram
`Send` of the port `Channel` (`channel-choice`) SHALL post one message of its text, Markdown, unchanged: cut by the
adapter's one cut, turned into a rich message by `markdown`, posted by the adapter's one `send`. An address that is
no chat's decimal identifier SHALL be refused for good with `address "<address>" is not a chat identifier`, and so
SHALL an answer of Telegram with a status from 400 to 499 other than 429; any other failure is a message that did
not arrive.

#### Scenario: Pipeline: An address that is not a chat identifier is refused without a call
- **WHEN** the channel is called with the address `abc`
- **THEN** it returns an error that names `abc` and posts nothing to the Bot API

### Requirement: What formatted-answers stores
The capability SHALL store nothing: no table, no secret, no file. The Markdown of an answer is the text the journal
already holds (`telegram-text-turn`), and the adapter keeps nothing of a sent message.

#### Scenario: A formatted answer needs nothing kept across a restart
- **GIVEN** the production installation
- **WHEN** the core is restarted and the owner then asks for a word in bold
- **THEN** the owner reads the word bold, with no `*`

### Requirement: The configuration of the Telegram adapter
The adapter SHALL read, by `internal/environment`, `DUQ_TELEGRAM_API_URL` (a URL) and the integers
`DUQ_TELEGRAM_POLL_TIMEOUT`, `DUQ_TELEGRAM_POLL_GRACE`, `DUQ_TELEGRAM_CALL_TIMEOUT`, `DUQ_TELEGRAM_DRAFTS_SHORT`,
`DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS`, `DUQ_TELEGRAM_DRAFTS_LONG` and `DUQ_TELEGRAM_DRAFTS_LONG_SECONDS`. A missing or
empty one, a URL that does not parse and an integer that is no number or not above zero SHALL be refused with an
error naming the variable. None has a default in code.

#### Scenario: Pipeline: A number of the Telegram adapter that is not above zero is refused by its name
- **WHEN** the adapter builds its channel with one of its seven integers set to `0`
- **THEN** it returns an error that names that variable, and no channel

### Requirement: The libraries of formatted-answers
`github.com/mymmrac/telego` SHALL make every call of the Bot API, and `github.com/cenkalti/backoff/v5` the growing
pause between failed polls. Written by hand: the cut of a text (the Bot API cuts nothing; it counts UTF-16 units and
keeps a fence), the pace of drafts (an exact sliding window: a token bucket lets a burst pass Telegram's limit) and
the token replaced by `<token>` in a call's error (the library quotes the address that holds it).

#### Scenario: Pipeline: A call that cannot reach Telegram is told without the token
- **GIVEN** a Telegram channel whose transport fails every request
- **WHEN** `Check` is called
- **THEN** its error names the call and does not hold the token

### Requirement: Every call of the Bot API is bounded in time
A call of the Bot API other than `getUpdates` SHALL take at most `DUQ_TELEGRAM_CALL_TIMEOUT` seconds: after them the
adapter SHALL end the call with an error, which is the failure of whatever made the call. `getUpdates` keeps its own
bound, `DUQ_TELEGRAM_POLL_TIMEOUT` and `DUQ_TELEGRAM_POLL_GRACE`. `deploy/.env.example` SHALL list the variable, and
the installer adds it to an existing configuration as it adds every variable of that file.

#### Scenario: Pipeline: A send that Telegram does not answer ends at the time bound
- **GIVEN** a Telegram channel whose `DUQ_TELEGRAM_CALL_TIMEOUT` is `30`, a transport that answers no request until
  its context ends, and the fake clock of `testing/synctest`
- **WHEN** `Send` is called and 30 seconds pass
- **THEN** `Send` returns an error of the deadline, and it had not returned a second before

#### Scenario: Pipeline: A long poll is not cut at the bound of a call
- **GIVEN** a Telegram channel whose `DUQ_TELEGRAM_CALL_TIMEOUT` is `5`, `DUQ_TELEGRAM_POLL_TIMEOUT` `50` and
  `DUQ_TELEGRAM_POLL_GRACE` `10`, and a transport that answers `getUpdates` after 50 seconds of the fake clock
- **WHEN** `Receive` polls
- **THEN** the poll returns Telegram's answer, not an error of the deadline

#### Scenario: The deployed installation holds the time bound of a call
- **GIVEN** the production installation, whose `.env` was written before this version
- **WHEN** the new version is deployed
- **THEN** the `.env` holds `DUQ_TELEGRAM_CALL_TIMEOUT` with the value of `deploy/.env.example`, the core is
  running, and the owner's message is answered

### Requirement: A text no model wrote is shown as it is written

The reply of a command, with or without buttons, and the text `Turn failed: <cause>` SHALL be given to the channel as
`channel.Plain` returns them: the Markdown that shows a text as it is, each character that writes a mark escaped by a
backslash, `<` and `&` written as `&lt;` and `&amp;`, and the spaces a line begins with made spaces that do not
break. The draft of an answer SHALL escape the block being written by the same function.

#### Scenario: The owner reads the whole form of a key
- **GIVEN** the production installation
- **WHEN** the owner sends `/key`
- **THEN** the owner reads `/key <name> <key>` and `/key <name> <value> <key>` in the answer

#### Scenario: Pipeline: A text of Duq keeps its brackets, marks and indents
- **WHEN** `Plain` is given `/key srv <key>`, `  __init__: asks` and `plain words`
- **THEN** it returns `/key srv &lt;key\>`, two spaces that do not break and `\_\_init\_\_: asks`, and `plain words`

#### Scenario: Pipeline: The reply of a command is shown as it is written
- **GIVEN** a command that replies `Send /key srv <key>`, and one that replies `a_b` with a choice
- **WHEN** the owner calls each in a channel with choices
- **THEN** the channel is given `Send /key srv &lt;key\>`, and `a\_b` with the button

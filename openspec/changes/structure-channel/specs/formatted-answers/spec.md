## MODIFIED Requirements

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
- **WHEN** the channel sends the lines `first` and `second`, then after an empty line a fenced code block of two lines
- **THEN** the Markdown of the message and of its draft is `first`, two spaces, a line break and `second`, and the
  code block's lines are sent as they are

#### Scenario: An escaped mark is shown as its character
- **WHEN** Duq's answer is `2 \* 3 &amp; 4`
- **THEN** the owner reads `2 * 3 & 4`, not formatted

## REMOVED Requirements

### Requirement: Code is shown in a monospace font
**Reason**: it states a layout Duq built itself (a mark around code applied to the text around the code); the
adapter no longer builds the rich form of a mark, Telegram renders the Markdown.
**Migration**: the requirement `Code is shown as code` keeps what the owner observes of a code span and of a fenced
code block; how a mark around code is drawn is Telegram's.

### Requirement: Quotations are block quotations
**Reason**: it states how Duq laid out a quotation inside a quotation; Telegram renders the Markdown.
**Migration**: the requirement `A quotation is shown as a quotation` keeps what the owner observes.

## ADDED Requirements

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
the cut of a text; `draft.go`, a draft and its pace; `approval.go`, a card; `choice.go`, the choice buttons.

#### Scenario: Pipeline: Every text and every card leaves the adapter by sendRichMessage
- **GIVEN** a Telegram channel talking to a transport of the test
- **WHEN** `Send`, `SendChoices` and `SendApproval` are called
- **THEN** each posts `sendRichMessage` and no other sending method of the Bot API

### Requirement: The port Channel carries Markdown to Telegram
`Send(ctx context.Context, address, text string) error` of the port `Channel` (`channel-choice`) SHALL post `text`,
Markdown, unchanged, by `markdown(text string) []telego.InputRichMessage` and
`send(ctx, chatID int64, messages []telego.InputRichMessage, markup telego.ReplyMarkup) (*telego.Message, error)`.
`address` is a chat's decimal identifier; another one is the error `address "<address>" is not a chat identifier`.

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
`DUQ_TELEGRAM_POLL_TIMEOUT`, `DUQ_TELEGRAM_POLL_GRACE`, `DUQ_TELEGRAM_DRAFTS_SHORT`,
`DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS`, `DUQ_TELEGRAM_DRAFTS_LONG` and `DUQ_TELEGRAM_DRAFTS_LONG_SECONDS`. A missing or
empty one, a URL that does not parse and an integer that is no number or not above zero SHALL be refused with an
error that names the variable. None has a default in code.

#### Scenario: Pipeline: A number of the Telegram adapter that is not above zero is refused by its name
- **WHEN** the adapter builds its channel with one of its six integers set to `0`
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

### Requirement: The budget of formatted-answers
`internal/channel/telegram` SHALL hold at most 804 lines of working code (no blank line, no comment) and at most 1022
lines of tests.

#### Scenario: Pipeline: The Telegram adapter stays inside its budget
- **WHEN** a pull request changes `internal/channel/telegram`
- **THEN** the two counts its description states, working code and tests, are not above 804 and 1022

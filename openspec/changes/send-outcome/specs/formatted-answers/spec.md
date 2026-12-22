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
- **WHEN** the channel sends the lines `first` and `second`, then after an empty line a fenced code block of two
  lines, and drafts the same text followed by an empty line
- **THEN** the Markdown of the message and of the draft is `first`, two spaces, a line break and `second`, and the
  code block's lines are sent as they are

#### Scenario: An escaped mark is shown as its character
- **WHEN** Duq's answer is `2 \* 3 &amp; 4`
- **THEN** the owner reads `2 * 3 & 4`, not formatted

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

## MODIFIED Requirements

### Requirement: The port Channel carries Markdown to Telegram
`Send` of the port `Channel` (`channel-choice`) SHALL post one message of its text, Markdown, unchanged: the text
is cut by the adapter's one cut, the message of the number asked for is turned into a rich message by `markdown`
and posted by the adapter's one `send`. The address is a chat's decimal identifier; another one is the error
`address "<address>" is not a chat identifier`.

#### Scenario: Pipeline: An address that is not a chat identifier is refused without a call
- **WHEN** the channel is called with the address `abc`
- **THEN** it returns an error that names `abc` and posts nothing to the Bot API

### Requirement: The configuration of the Telegram adapter
The adapter SHALL read, by `internal/environment`, `DUQ_TELEGRAM_API_URL` (a URL) and the integers
`DUQ_TELEGRAM_POLL_TIMEOUT`, `DUQ_TELEGRAM_POLL_GRACE`, `DUQ_TELEGRAM_CALL_TIMEOUT`, `DUQ_TELEGRAM_DRAFTS_SHORT`,
`DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS`, `DUQ_TELEGRAM_DRAFTS_LONG` and `DUQ_TELEGRAM_DRAFTS_LONG_SECONDS`. A missing or
empty one, a URL that does not parse and an integer that is no number or not above zero SHALL be refused with an
error that names the variable. None has a default in code.

#### Scenario: Pipeline: A number of the Telegram adapter that is not above zero is refused by its name
- **WHEN** the adapter builds its channel with one of its seven integers set to `0`
- **THEN** it returns an error that names that variable, and no channel

## ADDED Requirements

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

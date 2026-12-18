## MODIFIED Requirements

### Requirement: The owner is paired by a code
`duq-gateway pair` SHALL make a code of 8 cryptographically random characters of `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, kept
only in its process; SHALL print `Open this link in Telegram: <link>` with the channel's link for the code; SHALL make
the sender of the first private message that carries the code the owner; and SHALL print `Owner: <name>`. Other
messages of the wait SHALL be confirmed and ignored.

#### Scenario: Owner is paired by the link
- **GIVEN** a database without an owner, and a bot `duq_bot`
- **WHEN** `duq-gateway pair` runs and the user `Ann` opens the link it printed in Telegram
- **THEN** it has printed `Open this link in Telegram: https://t.me/duq_bot?start=<code>`, where `<code>` is 8
  characters of the alphabet, then `Owner: Ann`, and exits with 0
- **AND** `duq-gateway pair --status` exits with 0

#### Scenario: Message without the code does not pair
- **GIVEN** `duq-gateway pair` waiting for its code
- **WHEN** the user `Bob` sends `hello` to the bot in a private chat, and then `Ann` sends the code
- **THEN** it prints `Owner: Ann`, and the core, once started, answers neither message

#### Scenario: Pipeline: Pairing codes are random characters of the alphabet
- **WHEN** two pairing codes are made
- **THEN** each has 8 characters of `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, and they differ

### Requirement: The owner is paired by a known identifier
`duq-gateway pair --external-id <id>` SHALL pair the owner in the configured channel with the account whose platform
identifier and address are `<id>`, SHALL ask nobody and call no platform, and SHALL print `Owner: <id>`.

#### Scenario: Pipeline: Pairing by an identifier
- **GIVEN** a database without an owner
- **WHEN** `duq-gateway pair --external-id 42` runs
- **THEN** it prints `Owner: 42` and exits with 0, and `duq-gateway pair --status` then exits with 0

### Requirement: Pairing status tells whether an owner exists
`duq-gateway pair --status` SHALL exit with 0 when an owner exists, with 1 and no output when none exists, and with 2 and one
line `duq-gateway: <error>` on standard error when it cannot tell.

#### Scenario: Pipeline: Pairing status without an owner
- **GIVEN** a database without an owner
- **WHEN** `duq-gateway pair --status` runs
- **THEN** it exits with 1 and prints nothing

#### Scenario: Pipeline: Pairing status reports an error
- **GIVEN** `DUQ_POSTGRES_DSN` pointing to a closed port
- **WHEN** `duq-gateway pair --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq-gateway: ` and contains `DUQ_POSTGRES_DSN`

### Requirement: An interrupt ends the pairing
`duq-gateway pair` SHALL end with the exit status 130 and the single line `duq-gateway: interrupted` on standard error, on a line of
its own, when it fails after `SIGINT` or `SIGTERM` arrived or when Ctrl-C is pressed in its styled wait.

#### Scenario: Ctrl-C ends the pairing
- **GIVEN** the install command waiting after `Open this link in Telegram: <link>`
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq-gateway: interrupted` and ends with a non-zero status, and no owner is stored

#### Scenario: Pipeline: The line after Ctrl-C in the styled wait is a line of its own
- **GIVEN** the styled pairing on a terminal, waiting with `Waiting for you in Telegram`
- **WHEN** Ctrl-C is pressed and a line is written after the wait ended
- **THEN** the wait returns the interruption, and that line is a row of its own on the screen

### Requirement: The pairing on a terminal is styled
On a terminal the pairing SHALL show `Open this link in Telegram:`, under it the link as `link-buttons` draws it (one
OSC 8 hyperlink to the link in the accent colour alone on its line, the one dim hint line under it, no button), a QR
code of the link under the hint where the terminal has room for it, an animated duck with `Waiting for you in Telegram`
while it waits, and `✓ Owner: <name>` once paired. The link SHALL open only by the owner's click; Ctrl-C there SHALL
end it as an interrupt does.

#### Scenario: Pipeline: The pairing on a terminal shows the link, the duck and the owner
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown and the wait ends with `Owner: Ann`
- **THEN** the screen shows `Open this link in Telegram:`, the link, the hint line and a duck with
  `Waiting for you in Telegram` while it waits, and `✓ Owner: Ann` in place of the duck's line once it ended

#### Scenario: Pipeline: The pairing link is one hyperlink with one hint line under it
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the row under the prompt is exactly the link, the next row is
  `Ctrl+click opens the link · right-click copies it`, the screen holds no button, and the output holds one hyperlink,
  opened with `id=duq-link` and that exact link and closed, around exactly the link

#### Scenario: Pipeline: Without colours the pairing link keeps its hyperlink and its hint
- **GIVEN** the styled screen on a terminal with `NO_COLOR` set
- **WHEN** the link is shown
- **THEN** the output holds the link, the hint line and the one hyperlink, no colour sequence, no button and no QR code

#### Scenario: Pipeline: A dumb terminal gets the pairing link as text
- **GIVEN** the styled screen on a terminal with `TERM=dumb`
- **WHEN** the link is shown
- **THEN** the output is the prompt and the link, with no escape sequence, no hint line and no QR code

#### Scenario: The owner opens the bot by the QR code
- **GIVEN** the install command run over SSH from the owner's terminal of at least 80 columns and 24 rows, without an
  owner paired
- **WHEN** the owner points the phone's camera at the QR code under the hint and opens what it reads
- **THEN** Telegram on the phone opens the bot with the start code, and following it pairs the owner

#### Scenario: The owner opens the pairing link with Ctrl+click in the Claude desktop terminal
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux, without
  an owner paired
- **WHEN** the owner Ctrl+clicks the link under `Open this link in Telegram:`
- **THEN** the system browser opens the bot's page with the start code without a confirmation dialog, and following it
  pairs the owner

#### Scenario: The owner copies the pairing link in the Claude desktop terminal
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux, showing
  the pairing link
- **WHEN** the owner triple-clicks the link, presses Ctrl+Shift+C and pastes into the browser's address bar
- **THEN** the pasted text is exactly the link, and opening it shows the bot's page with the start code

### Requirement: Without a terminal the pairing prints the link as text
When its standard input or its standard output is not a terminal, `duq-gateway pair` SHALL print
`Open this link in Telegram: <link>` as one line without any escape sequence, and no hint line.

#### Scenario: Pipeline: The plain pairing prints the link as one line
- **GIVEN** the plain pairing
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the output is `Open this link in Telegram: https://t.me/duq_bot?start=ABCDEFGH` and a line end, with no
  escape sequence


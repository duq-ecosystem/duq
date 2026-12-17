# owner-identity Specification

## Purpose

Duq serves one owner. The first person who opens the pairing link of the installation becomes that owner; every
inbound message is checked against the owner before it starts a turn, and anybody else is told that Duq is not
theirs.

## Requirements

### Requirement: Duq knows people, not platform identifiers
Duq SHALL keep every person it knows as a user with an identifier of its own, and how that person is known in a
channel as an account: the channel, the platform's identifier of the person, and the address an answer to the person
goes to. A platform's identifier SHALL be the key of an account only, never of a user. At most one user SHALL be the
owner; the database SHALL refuse a second.

#### Scenario: Pipeline: The database refuses a second owner
- **GIVEN** a database with an owner
- **WHEN** a second user with `owner = true` is inserted
- **THEN** the insert fails, and the database holds one owner

#### Scenario: Pipeline: An unknown account resolves to nobody
- **GIVEN** a database with an owner known in `telegram` as `42`
- **WHEN** the account `telegram`, `41` is resolved
- **THEN** no user is found

### Requirement: The owner is paired by a code
`duq pair` SHALL make a code of 8 cryptographically random characters of `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, kept
only in its process; SHALL print `Open this link in Telegram: <link>` with the channel's link for the code; SHALL make
the sender of the first private message that carries the code the owner; and SHALL print `Owner: <name>`. Other
messages of the wait SHALL be confirmed and ignored.

#### Scenario: Owner is paired by the link
- **GIVEN** a database without an owner, and a bot `duq_bot`
- **WHEN** `duq pair` runs and the user `Ann` opens the link it printed in Telegram
- **THEN** it has printed `Open this link in Telegram: https://t.me/duq_bot?start=<code>`, where `<code>` is 8
  characters of the alphabet, then `Owner: Ann`, and exits with 0
- **AND** `duq pair --status` exits with 0

#### Scenario: Message without the code does not pair
- **GIVEN** `duq pair` waiting for its code
- **WHEN** the user `Bob` sends `hello` to the bot in a private chat, and then `Ann` sends the code
- **THEN** it prints `Owner: Ann`, and the core, once started, answers neither message

#### Scenario: Pipeline: Pairing codes are random characters of the alphabet
- **WHEN** two pairing codes are made
- **THEN** each has 8 characters of `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, and they differ

### Requirement: Telegram pairs by the start link of the bot
In Telegram the link of a code SHALL be `https://t.me/<bot username>?start=<code>`, and a private message SHALL carry
the code when its text is `/start <code>`, which Telegram sends when Start is pressed on that link, or exactly
`<code>`.

#### Scenario: Pipeline: A Telegram message carries the code as a start command or as itself
- **GIVEN** the code `K7PQ2MXA`
- **WHEN** the texts `/start K7PQ2MXA`, `K7PQ2MXA`, `/start`, `k7pq2mxa` and `hello K7PQ2MXA` are checked
- **THEN** only the first two carry the code

#### Scenario: Pipeline: The Telegram link names the bot and the code
- **WHEN** the link of the bot `duq_bot` for the code `K7PQ2MXA` is made
- **THEN** it is `https://t.me/duq_bot?start=K7PQ2MXA`

### Requirement: Pairing again replaces the owner's account in that channel
Pairing when an owner exists SHALL keep the owner and SHALL leave the owner exactly one account in the paired
channel: the paired one. The first pairing SHALL create the owner.

#### Scenario: Pipeline: The first pairing creates the owner
- **GIVEN** a database without users
- **WHEN** the owner is paired with the account `telegram`, `42`, address `42`
- **THEN** the database holds one user, the owner, whose one account is `telegram`, `42`, address `42`

#### Scenario: Pipeline: Pairing again in a channel replaces the owner's account
- **GIVEN** an owner known in `telegram` as `42`
- **WHEN** the owner is paired with the account `telegram`, `43`, address `43`
- **THEN** the owner is the same user, `telegram`, `43` resolves to the owner, and `telegram`, `42` resolves to nobody

#### Scenario: Pipeline: Pairing the same account again keeps one account
- **GIVEN** an owner known in `telegram` as `42` with the address `42`
- **WHEN** the owner is paired with the account `telegram`, `42`, address `420`
- **THEN** the owner is the same user with one account in `telegram`, whose address is `420`

### Requirement: The owner is paired by a known identifier
`duq pair --external-id <id>` SHALL pair the owner in the configured channel with the account whose platform
identifier and address are `<id>`, SHALL ask nobody and call no platform, and SHALL print `Owner: <id>`.

#### Scenario: Pipeline: Pairing by an identifier
- **GIVEN** a database without an owner
- **WHEN** `duq pair --external-id 42` runs
- **THEN** it prints `Owner: 42` and exits with 0, and `duq pair --status` then exits with 0

### Requirement: Pairing status tells whether an owner exists
`duq pair --status` SHALL exit with 0 when an owner exists, with 1 and no output when none exists, and with 2 and one
line `duq: <error>` on standard error when it cannot tell.

#### Scenario: Pipeline: Pairing status without an owner
- **GIVEN** a database without an owner
- **WHEN** `duq pair --status` runs
- **THEN** it exits with 1 and prints nothing

#### Scenario: Pipeline: Pairing status reports an error
- **GIVEN** `DUQ_POSTGRES_DSN` pointing to a closed port
- **WHEN** `duq pair --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq: ` and contains `DUQ_POSTGRES_DSN`

### Requirement: An interrupt ends the pairing
`duq pair` SHALL end with the exit status 130 and the single line `duq: interrupted` on standard error, on a line of
its own, when it fails after `SIGINT` or `SIGTERM` arrived or when Ctrl-C is pressed in its styled wait.

#### Scenario: Ctrl-C ends the pairing
- **GIVEN** the install command waiting after `Open this link in Telegram: <link>`
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted` and ends with a non-zero status, and no owner is stored

#### Scenario: Pipeline: The line after Ctrl-C in the styled wait is a line of its own
- **GIVEN** the styled pairing on a terminal, waiting with `Waiting for you in Telegram`
- **WHEN** Ctrl-C is pressed and a line is written after the wait ended
- **THEN** the wait returns the interruption, and that line is a row of its own on the screen

### Requirement: An input of the owner names the owner
The core SHALL resolve the sender of every inbound message of a channel before the message enters the inbox. The
`duq.inbox.v1.Input` of a message of the owner SHALL carry the owner's identifier as `user`, and the data of its
`input.received` SHALL hold it as `"user": "<uuid>"`.

#### Scenario: Pipeline: The input of the owner names the owner
- **GIVEN** a core whose owner is known in `telegram` as `4242`
- **WHEN** the channel hands over the text `hello` of the sender `4242`
- **THEN** the journal holds one `input.received` whose data holds the owner's identifier as `user`

#### Scenario: The owner's message is recorded with the owner
- **GIVEN** the production installation
- **WHEN** the owner sends `hello`
- **THEN** the `input.received` of that message holds `"user"` equal to the `id` of the one row of `users` with
  `owner = true`

### Requirement: The pairing on a terminal is styled
On a terminal `duq pair` SHALL show `Open this link in Telegram:` with the link on a line of its own as a terminal
hyperlink (OSC 8) whose target is the link, the dim line `Open the link with Ctrl+click (Cmd+click on macOS) where
supported, or copy it.` under it, a QR code of the link under the hint where the terminal has room for it, an
animated duck with `Waiting for you in Telegram` while it waits, and `✓ Owner: <name>` once paired; Ctrl-C there SHALL
end it as an interrupt does.

#### Scenario: Pipeline: The pairing on a terminal shows the link, the duck and the owner
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown and the wait ends with `Owner: Ann`
- **THEN** the screen shows `Open this link in Telegram:`, the link, the hint line and a duck with
  `Waiting for you in Telegram` while it waits, and `✓ Owner: Ann` in place of the duck's line once it ended

#### Scenario: Pipeline: The pairing link is one terminal hyperlink
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the output holds `ESC]8;;https://t.me/duq_bot?start=ABCDEFGH BEL`, the link, and `ESC]8;; BEL` (written
  without the spaces), and the hint line follows on a row of its own

#### Scenario: Pipeline: Without colours the pairing link stays a hyperlink
- **GIVEN** the styled screen on a terminal with `NO_COLOR` set
- **WHEN** the link is shown
- **THEN** the output holds the hyperlink sequence around the link, no colour sequence and no QR code

#### Scenario: Pipeline: A dumb terminal gets the pairing link as text
- **GIVEN** the styled screen on a terminal with `TERM=dumb`
- **WHEN** the link is shown
- **THEN** the output holds the link and the hint line, no escape sequence and no QR code

#### Scenario: The owner opens the bot by the QR code
- **GIVEN** the install command run over SSH from GNOME Terminal of 80 columns and 24 rows on the owner's desktop,
  without an owner paired
- **WHEN** the owner points the phone's camera at the QR code under the hint and opens what it reads
- **THEN** Telegram on the phone opens the bot with the start code, and following it pairs the owner

#### Scenario: The owner opens the pairing link with Ctrl+click
- **GIVEN** the install command run over SSH from GNOME Terminal on the owner's desktop, without an owner paired
- **WHEN** the owner Ctrl+clicks the link under `Open this link in Telegram:`
- **THEN** the browser opens the bot's page with the start code, and following it pairs the owner

#### Scenario: The owner copies the pairing link from the right-click menu
- **GIVEN** the install command run over SSH from GNOME Terminal on the owner's desktop, showing the pairing link
- **WHEN** the owner right-clicks the link and chooses Copy Link, and pastes it into the browser's address bar
- **THEN** the pasted text is exactly the link, on one line, and opening it shows the bot's page with the start code

#### Scenario: A terminal without hyperlinks shows the pairing link whole
- **GIVEN** the install command run over SSH inside tmux without the `hyperlinks` terminal feature, without an owner
  paired
- **WHEN** the pairing link is shown
- **THEN** the screen shows the whole link as text on its own row, with no stray characters around it

### Requirement: The styled pairing shows a QR code of the link
On a terminal that shows colours, the styled pairing SHALL draw under the hint line a QR code of the pairing link, of
error correction level L with a quiet zone of 2 modules, in half-block characters (`▀`, `▄`, `█` and the space; two
rows of modules to a row of the terminal, one module to a column), dark modules in the ANSI 256 colour 16 on light
modules in 231. Where the terminal shows no colours, and in the plain pairing, there SHALL be no QR code.

#### Scenario: Pipeline: The QR code under the hint is the pairing link
- **GIVEN** the styled screen on a colour terminal of 100 columns and 30 rows
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the rows under the hint line, read as modules from their half-block characters, are the QR code of level L
  of the link with a quiet zone of 2 modules, and the empty line and the wait follow them

### Requirement: The QR code is drawn only where it fits
The styled pairing SHALL draw the QR code only when the terminal has at least as many columns as the code with its
quiet zone has modules, and at least as many rows as the code takes plus 5 (the prompt, the link, the hint, the empty
line and the wait's line); otherwise it SHALL show the pairing without a QR code.

#### Scenario: Pipeline: A terminal exactly as large as the QR code needs shows it
- **GIVEN** the styled screen on a colour terminal exactly as wide as the code with its quiet zone and exactly as
  high as its rows plus 5
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the QR code is drawn

#### Scenario: Pipeline: A terminal too narrow or too short shows no QR code
- **GIVEN** the styled screen on a colour terminal one column narrower, and on one one row shorter, than the code
  needs
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the screen shows the prompt, the link and the hint, and no half-block character

### Requirement: Without a terminal the pairing prints the link as text
When its standard input or its standard output is not a terminal, `duq pair` SHALL print
`Open this link in Telegram: <link>` as one line without any escape sequence, and no hint line.

#### Scenario: Pipeline: The plain pairing prints the link as one line
- **GIVEN** the plain pairing
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the output is `Open this link in Telegram: https://t.me/duq_bot?start=ABCDEFGH` and a line end, with no
  escape sequence

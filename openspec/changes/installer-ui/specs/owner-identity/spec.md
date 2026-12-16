## MODIFIED Requirements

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

### Requirement: An interrupt ends the pairing
`duq pair` SHALL end with the exit status 130 and the single line `duq: interrupted` on standard error when it fails
after `SIGINT` or `SIGTERM` arrived.

#### Scenario: Ctrl-C ends the pairing
- **GIVEN** the install command waiting after `Open this link in Telegram: <link>`
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted` and ends with a non-zero status, and no owner is stored

## ADDED Requirements

### Requirement: The pairing on a terminal is styled
On a terminal `duq pair` SHALL show `Open this link in Telegram:` with the link on a line of its own, an animated duck
with `Waiting for you in Telegram` while it waits, and `✓ Owner: <name>` once paired; Ctrl-C there SHALL end it as an
interrupt does.

#### Scenario: Pipeline: The pairing on a terminal shows the link, the duck and the owner
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown and the wait ends with `Owner: Ann`
- **THEN** the screen shows `Open this link in Telegram:`, the link and a duck with `Waiting for you in Telegram`
  while it waits, and `✓ Owner: Ann` in place of the duck's line once it ended

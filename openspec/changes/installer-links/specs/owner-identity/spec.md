## MODIFIED Requirements

### Requirement: The pairing on a terminal is styled
On a terminal `duq pair` SHALL show `Open this link in Telegram:` with the link on a line of its own as a terminal
hyperlink (OSC 8) whose target is the link, the dim line `Ctrl+click a link to open it (Cmd+click on macOS), or
right-click it and choose Copy Link.` under it, an animated duck with `Waiting for you in Telegram` while it waits, and
`✓ Owner: <name>` once paired; Ctrl-C there SHALL end it as an interrupt does.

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
- **THEN** the output holds the hyperlink sequence around the link and no colour sequence

#### Scenario: Pipeline: A dumb terminal gets the pairing link as text
- **GIVEN** the styled screen on a terminal with `TERM=dumb`
- **WHEN** the link is shown
- **THEN** the output holds the link and the hint line and no escape sequence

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

## ADDED Requirements

### Requirement: Without a terminal the pairing prints the link as text
When its standard input or its standard output is not a terminal, `duq pair` SHALL print
`Open this link in Telegram: <link>` as one line without any escape sequence, and no hint line.

#### Scenario: Pipeline: The plain pairing prints the link as one line
- **GIVEN** the plain pairing
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the output is `Open this link in Telegram: https://t.me/duq_bot?start=ABCDEFGH` and a line end, with no
  escape sequence
